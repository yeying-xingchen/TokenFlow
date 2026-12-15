package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// cnQuotaProber 抽象额度探测（*CNProviderQuotaService 实现，测试可替换）。
type cnQuotaProber interface {
	QueryUsage(ctx context.Context, accountID int64) (*CNProviderQuotaProbeResult, error)
}

// cnQuotaProbeConcurrency 周期任务并发探测额度账号的并发度。
const cnQuotaProbeConcurrency = 4

// CNProviderBalanceCheckService 仅调度聚合商共用的账号探测。
// Command Code 账号一次探测同时刷新窗口快照与积分余额，积分低于阈值时同样临时停调。
// Cline 账号同样一次探测刷新 ClinePass 窗口与积分，只冷却用完的一边（见 cline_usage.go）。
type CNProviderBalanceCheckService struct {
	accountRepo    AccountRepository
	balanceService *CNProviderBalanceService
	quotaService   cnQuotaProber
	cfg            *config.Config
	interval       time.Duration
	stopCh         chan struct{}
	stopOnce       sync.Once
	wg             sync.WaitGroup
}

// NewCNProviderBalanceCheckService 构造周期余额/额度检测服务。
// interval <= 0 时 Start() 直接返回（不启动），便于通过配置关闭。
func NewCNProviderBalanceCheckService(
	accountRepo AccountRepository,
	balanceService *CNProviderBalanceService,
	quotaService *CNProviderQuotaService,
	cfg *config.Config,
	interval time.Duration,
) *CNProviderBalanceCheckService {
	return &CNProviderBalanceCheckService{
		accountRepo:    accountRepo,
		balanceService: balanceService,
		quotaService:   quotaService,
		cfg:            cfg,
		interval:       interval,
		stopCh:         make(chan struct{}),
	}
}

func (s *CNProviderBalanceCheckService) Start() {
	if s == nil || s.accountRepo == nil || s.quotaService == nil || s.cfg == nil {
		return
	}
	if !s.cfg.Gateway.CNProviders.BalanceCheckEnabled {
		return
	}
	if s.interval <= 0 {
		return
	}
	log.Printf("[ProviderUsage] started (interval=%s threshold=%.2f)", s.interval, s.cfg.Gateway.CNProviders.BalanceThreshold)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		// 启动后先等待一个周期再首次探测，避免与进程启动峰重叠。
		for {
			select {
			case <-ticker.C:
				s.runOnce()
			case <-s.stopCh:
				return
			}
		}
	}()
}

func (s *CNProviderBalanceCheckService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	s.wg.Wait()
}

func (s *CNProviderBalanceCheckService) runOnce() {
	accountTargets := s.collectAccountProbeTargets()
	if len(accountTargets) == 0 {
		return
	}
	batches := (len(accountTargets) + cnQuotaProbeConcurrency - 1) / cnQuotaProbeConcurrency
	timeout := 30*time.Second + time.Duration(batches)*15*time.Second
	if timeout > 300*time.Second {
		timeout = 300 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	threshold := s.cfg.Gateway.CNProviders.BalanceThreshold
	paused, cleared := 0, 0
	sem := make(chan struct{}, cnQuotaProbeConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, target := range accountTargets {
		wg.Add(1)
		go func(t accountProbeTarget) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			switch t.check(ctx, t.account, threshold) {
			case cnBalancePaused:
				mu.Lock()
				paused++
				mu.Unlock()
			case cnBalanceCleared:
				mu.Lock()
				cleared++
				mu.Unlock()
			}
		}(target)
	}
	wg.Wait()

	if paused > 0 || cleared > 0 {
		log.Printf("[ProviderUsage] paused=%d cleared=%d (threshold=%.2f)", paused, cleared, threshold)
	}
}

// accountProbeCheck 是走账号接口探测的平台的周期检测函数。
type accountProbeCheck func(ctx context.Context, account *Account, threshold float64) cnBalanceCheckOutcome

// accountProbeTarget 是一个待检测账号与其平台的检测函数。
type accountProbeTarget struct {
	account *Account
	check   accountProbeCheck
}

// collectAccountProbeTargets 选出走账号接口探测的平台上、官方主机上激活的账号，并配上
// 该平台的检测函数。一次探测同时刷新窗口快照与积分余额：
//   - Command Code：手动可调度的账号再按积分余额停调 / 恢复（窗口快照供阈值停调读取）；
//   - Cline：探测中按结果设置或解除两个钱包的冷却，不停整个账号。
func (s *CNProviderBalanceCheckService) collectAccountProbeTargets() []accountProbeTarget {
	if s.quotaService == nil {
		return nil
	}
	var targets []accountProbeTarget
	for _, p := range []struct {
		platform  string
		supported func(*Account) bool
		check     accountProbeCheck
	}{
		{PlatformCommandCode, (*Account).commandCodeUsageSupported, s.checkCommandCode},
		{PlatformCline, (*Account).clineAccountAPISupported, s.checkCline},
	} {
		accounts, err := s.accountRepo.ListByPlatform(context.Background(), p.platform)
		if err != nil {
			log.Printf("[ProviderUsage] list %s accounts failed: %v", p.platform, err)
			continue
		}
		for i := range accounts {
			if account := &accounts[i]; account.IsActive() && p.supported(account) {
				targets = append(targets, accountProbeTarget{account: account, check: p.check})
			}
		}
	}
	return targets
}

// checkCommandCode 探测 Command Code 窗口与积分；手动可调度的账号再按积分余额停调 / 恢复。
func (s *CNProviderBalanceCheckService) checkCommandCode(ctx context.Context, account *Account, threshold float64) cnBalanceCheckOutcome {
	result, err := s.quotaService.QueryUsage(ctx, account.ID)
	if err != nil {
		log.Printf("[ProviderUsage] command code usage account %d failed: %v", account.ID, err)
		return cnBalanceNoChange
	}
	if result == nil || !result.Success || result.Balance == nil {
		if result != nil && result.Error != "" {
			log.Printf("[ProviderUsage] command code usage account %d error: %s", account.ID, result.Error)
		}
		return cnBalanceNoChange
	}
	if !account.Schedulable {
		return cnBalanceNoChange
	}
	return s.applyBalanceResult(ctx, account, result.Balance, threshold)
}

// checkCline 探测 Cline 窗口与积分；钱包冷却在探测中按结果设置或解除，不停整个账号。
func (s *CNProviderBalanceCheckService) checkCline(ctx context.Context, account *Account, _ float64) cnBalanceCheckOutcome {
	result, err := s.quotaService.QueryUsage(ctx, account.ID)
	if err != nil {
		log.Printf("[ProviderUsage] cline usage account %d failed: %v", account.ID, err)
	} else if result != nil && !result.Success && result.Error != "" {
		log.Printf("[ProviderUsage] cline usage account %d error: %s", account.ID, result.Error)
	}
	return cnBalanceNoChange
}

type cnBalanceCheckOutcome int

const (
	cnBalanceNoChange cnBalanceCheckOutcome = iota
	cnBalancePaused
	cnBalanceCleared
)

// applyBalanceResult 按余额探测结果停调或恢复账号。
func (s *CNProviderBalanceCheckService) applyBalanceResult(ctx context.Context, account *Account, result *CNProviderBalanceResult, threshold float64) cnBalanceCheckOutcome {
	// 多币种账号任一币种余额达标即可继续调度；仅当全部低于
	// 阈值（或不可用）才停调。
	low := !result.Available || allCNBalancesBelowThreshold(result, threshold)
	if low {
		// 已被（任何来源）停调时不覆盖其 reason。
		if !account.IsSchedulable() {
			return cnBalanceNoChange
		}
		reason := cnBalanceLowReason(fmt.Sprintf("余额 %.4g %s 低于阈值 %.2f", result.Balance, result.Currency, threshold))
		if err := s.accountRepo.SetTempUnschedulable(ctx, account.ID, time.Now().Add(s.cooldown()), reason); err != nil {
			log.Printf("[ProviderUsage] pause account %d failed: %v", account.ID, err)
			return cnBalanceNoChange
		}
		log.Printf("[ProviderUsage] paused account %d (%s): balance=%.4g %s", account.ID, account.Platform, result.Balance, result.Currency)
		return cnBalancePaused
	}

	// 余额健康：仅清除「本服务写入」的临时停调（reason 前缀匹配），不触碰其他子系统。
	if account.TempUnschedulableUntil != nil && strings.HasPrefix(account.TempUnschedulableReason, cnBalanceLowReasonPrefix) {
		if err := s.accountRepo.ClearTempUnschedulable(ctx, account.ID); err != nil {
			log.Printf("[ProviderUsage] clear account %d failed: %v", account.ID, err)
			return cnBalanceNoChange
		}
		log.Printf("[ProviderUsage] reactivated account %d (%s): balance=%.4g %s", account.ID, account.Platform, result.Balance, result.Currency)
		return cnBalanceCleared
	}
	return cnBalanceNoChange
}

// allCNBalancesBelowThreshold 判断全部币种余额是否均低于阈值。
// 无明细时退回主币种判定（与旧行为一致）。
func allCNBalancesBelowThreshold(result *CNProviderBalanceResult, threshold float64) bool {
	if len(result.Balances) == 0 {
		return result.Balance < threshold
	}
	for _, entry := range result.Balances {
		if entry.Balance >= threshold {
			return false
		}
	}
	return true
}

// cooldown 返回临时停调持续时长（= 2× 检测周期），与响应式 402/429 路径一致。
func (s *CNProviderBalanceCheckService) cooldown() time.Duration {
	return cnBalanceCheckCooldown(s.cfg)
}
