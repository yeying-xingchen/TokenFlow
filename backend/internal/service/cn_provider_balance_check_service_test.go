package service

import (
	"context"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

// fakeCNQuotaProber 需要并发安全：runOnce 以 cnQuotaProbeConcurrency 并发调用 QueryUsage。
type fakeCNQuotaProber struct {
	mu     sync.Mutex
	probed []int64
}

func (f *fakeCNQuotaProber) QueryUsage(ctx context.Context, accountID int64) (*CNProviderQuotaProbeResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probed = append(f.probed, accountID)
	return &CNProviderQuotaProbeResult{Success: true, Persisted: true}, nil
}

type fakeCNCheckRepo struct {
	AccountRepository
	byPlatform map[string][]Account
	listed     []string
}

func (r *fakeCNCheckRepo) ListByPlatform(ctx context.Context, platform string) ([]Account, error) {
	r.listed = append(r.listed, platform)
	return r.byPlatform[platform], nil
}

func TestCNProviderBalanceCheckRunOnceOnlyProbesSupportedAccounts(t *testing.T) {
	repo := &fakeCNCheckRepo{byPlatform: map[string][]Account{
		PlatformCommandCode: {
			{ID: 1, Platform: PlatformCommandCode, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true},
			{ID: 2, Platform: PlatformCommandCode, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: false},
			{ID: 3, Platform: PlatformCommandCode, Type: AccountTypeAPIKey, Status: StatusDisabled},
			{ID: 4, Platform: PlatformCommandCode, Type: AccountTypeAPIKey, Status: StatusActive, Credentials: map[string]any{"base_url": "https://ollama.com"}},
		},
		PlatformCline: {{ID: 5, Platform: PlatformCline, Type: AccountTypeAPIKey, Status: StatusActive}},
	}}
	for _, platform := range []string{PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax} {
		repo.byPlatform[platform] = []Account{*codingAccount(platform), *paygAccount(platform)}
	}
	prober := &fakeCNQuotaProber{}
	svc := &CNProviderBalanceCheckService{accountRepo: repo, quotaService: prober, cfg: &config.Config{}}
	svc.runOnce()
	require.ElementsMatch(t, []string{PlatformCommandCode, PlatformCline}, repo.listed)
	require.ElementsMatch(t, []int64{1, 2, 5}, prober.probed)
}

func TestCNProviderBalanceCheckRunOnceWithoutQuotaService(t *testing.T) {
	repo := &fakeCNCheckRepo{}
	svc := &CNProviderBalanceCheckService{accountRepo: repo, cfg: &config.Config{}}
	svc.runOnce()
	require.Empty(t, repo.listed)
}

// 双币种停调判定：任一币种达标即不停调，全部低于阈值才停；
// 无明细时退回主币种（兼容旧结果）。
func TestAllCNBalancesBelowThreshold(t *testing.T) {
	dualLow := &CNProviderBalanceResult{
		Balance:  1.0,
		Currency: "CNY",
		Balances: []CNProviderBalanceEntry{
			{Currency: "CNY", Balance: 1.0},
			{Currency: "USD", Balance: 0.5},
		},
	}
	require.True(t, allCNBalancesBelowThreshold(dualLow, 5.0))

	dualMixed := &CNProviderBalanceResult{
		Balance:  1.0,
		Currency: "CNY",
		Balances: []CNProviderBalanceEntry{
			{Currency: "CNY", Balance: 1.0},
			{Currency: "USD", Balance: 20.0},
		},
	}
	require.False(t, allCNBalancesBelowThreshold(dualMixed, 5.0))

	// 无明细：按主币种判定（旧行为）。
	singleLow := &CNProviderBalanceResult{Balance: 1.0, Currency: "CNY"}
	require.True(t, allCNBalancesBelowThreshold(singleLow, 5.0))
	singleOK := &CNProviderBalanceResult{Balance: 10.0, Currency: "CNY"}
	require.False(t, allCNBalancesBelowThreshold(singleOK, 5.0))
}
