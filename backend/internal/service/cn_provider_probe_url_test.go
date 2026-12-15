package service

// 聚合商探测端点 URL 安全策略回归测试（review B4）：
// 配额/余额探测不得绕过 security.url_allowlist——base_url 衍生的探测端点
// 必须先过运营者策略，被拒绝时不得发起任何上游请求（API key 不出站）。

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

func cnProbeAllowlistConfig(hosts ...string) *config.Config {
	return &config.Config{
		Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{
				Enabled:       true,
				UpstreamHosts: hosts,
			},
		},
	}
}

func TestCNValidateProbeURL_AllowlistPolicy(t *testing.T) {
	cfg := cnProbeAllowlistConfig("opencode.ai", clineAPIHost)

	// 白名单内主机放行（保留完整路径）。
	ok, err := cnValidateProbeURL(cfg, "https://opencode.ai/zen/go/v1/usage")
	require.NoError(t, err)
	require.Equal(t, "https://opencode.ai/zen/go/v1/usage", ok)

	// 白名单外主机拒绝。
	_, err = cnValidateProbeURL(cfg, "https://relay.attacker.example/v1/usages")
	require.Error(t, err)
	require.Contains(t, err.Error(), "rejected by URL security policy")

	// 私网主机拒绝（内网探测面）。
	_, err = cnValidateProbeURL(cfg, "http://169.254.169.254/latest/meta-data")
	require.Error(t, err)

	// 白名单关闭：仅格式校验，任意 https 主机放行。
	formatOnly, err := cnValidateProbeURL(&config.Config{
		Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false}},
	}, "https://relay.attacker.example/v1/usages")
	require.NoError(t, err)
	require.Equal(t, "https://relay.attacker.example/v1/usages", formatOnly)
}

// recordingHTTPUpstream 断言探测被策略拒绝时没有任何上游请求发出。
type recordingHTTPUpstream struct{ calls int }

func (u *recordingHTTPUpstream) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	u.calls++
	return nil, context.DeadlineExceeded
}

func (u *recordingHTTPUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	u.calls++
	return nil, context.DeadlineExceeded
}

type fakeCNProbeAccountRepo struct {
	AccountRepository
	account *Account
}

func (r *fakeCNProbeAccountRepo) GetByID(ctx context.Context, id int64) (*Account, error) {
	return r.account, nil
}

func TestCNProviderQuotaService_RejectsURLBlockedByPolicy(t *testing.T) {
	repo := &fakeCNProbeAccountRepo{account: &Account{
		ID: 1, Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey, Status: StatusActive,
		Credentials: map[string]any{
			"account_mode": AccountModeGo,
			"api_key":      "sk-test",
			"base_url":     "https://relay.example.com/zen/go/v1",
		},
	}}
	upstream := &recordingHTTPUpstream{}
	svc := NewCNProviderQuotaService(repo, nil, upstream, cnProbeAllowlistConfig("opencode.ai"))

	_, err := svc.QueryUsage(context.Background(), 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "CN_QUOTA_URL_REJECTED")
	require.Zero(t, upstream.calls, "probe must not issue any upstream request when URL policy rejects the target")
}

type openCodeQuotaTestRepo struct {
	fakeCNProbeAccountRepo
	updates map[string]any
}

func (r *openCodeQuotaTestRepo) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	r.updates = updates
	return nil
}

type openCodeQuotaTestUpstream struct {
	recordingHTTPUpstream
	request *http.Request
}

func (u *openCodeQuotaTestUpstream) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	u.calls++
	u.request = req
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"usage":{"rolling":{"percent":25},"weekly":{"percent":20}}}`)),
	}, nil
}

func TestCNProviderQuotaService_OpenCodeGoOfficialHost(t *testing.T) {
	const host = "opencode.ai"
	for _, path := range []string{"/zen/go", "/zen/go/", "/zen/go/v1", "/zen/go/v1/"} {
		t.Run(host+path, func(t *testing.T) {
			repo := &openCodeQuotaTestRepo{fakeCNProbeAccountRepo: fakeCNProbeAccountRepo{account: &Account{
				ID: 1, Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
				Credentials: map[string]any{
					"account_mode": AccountModeGo,
					"api_key":      "test-only-placeholder",
					"base_url":     "https://" + host + path,
				},
			}}}
			upstream := &openCodeQuotaTestUpstream{}
			svc := NewCNProviderQuotaService(repo, nil, upstream, cnProbeAllowlistConfig(host))
			result, err := svc.QueryUsage(context.Background(), 1)
			require.NoError(t, err)
			require.True(t, result.Success)
			require.True(t, result.CredentialValid)
			require.True(t, result.Persisted)
			require.Equal(t, PlatformOpenCodeGo, result.Provider)
			require.Len(t, result.Tiers, 2)
			require.Equal(t, float64(25), result.Tiers[0].UsedPercent)
			require.Equal(t, float64(20), result.Tiers[1].UsedPercent)
			require.Equal(t, float64(25), repo.updates["opencode_go_5h_used_percent"])
			require.Equal(t, 1, upstream.calls)
			require.Equal(t, http.MethodGet, upstream.request.Method)
			require.Equal(t, "https://"+host+"/zen/go/v1/usage", upstream.request.URL.String())
			require.Equal(t, "Bearer test-only-placeholder", upstream.request.Header.Get("Authorization"))
		})
	}
}

// Cline 余额查询须通过全局 URL 策略。
func TestCNProviderBalanceService_RejectsURLBlockedByPolicy(t *testing.T) {
	repo := &fakeCNProbeAccountRepo{account: &Account{
		ID: 2, Platform: PlatformCline, Type: AccountTypeAPIKey, Status: StatusActive,
		Credentials: map[string]any{
			"account_mode": "payg",
			"api_key":      "sk-test",
		},
	}}
	upstream := &recordingHTTPUpstream{}
	svc := NewCNProviderBalanceService(repo, nil, upstream, cnProbeAllowlistConfig("example.com"))

	_, err := svc.QueryBalance(context.Background(), 2)
	require.Error(t, err)
	require.Contains(t, err.Error(), "CN_BALANCE_URL_REJECTED")
	require.Zero(t, upstream.calls, "probe must not issue any upstream request when URL policy rejects the target")
}

// 白名单包含官方主机的正常路径：URL 校验通过后才发出上游请求（此处允许到达
// httpUpstream 层即视为通过校验，不发真实网络）。
func TestCNProviderBalanceService_OfficialHostPassesValidation(t *testing.T) {
	repo := &fakeCNProbeAccountRepo{account: &Account{
		ID: 3, Platform: PlatformCline, Type: AccountTypeAPIKey, Status: StatusActive,
		Credentials: map[string]any{
			"account_mode": "payg",
			"api_key":      "sk-test",
		},
	}}
	upstream := &recordingHTTPUpstream{}
	svc := NewCNProviderBalanceService(repo, nil, upstream, cnProbeAllowlistConfig(clineAPIHost))

	_, _ = svc.QueryBalance(context.Background(), 3)
	require.Equal(t, 1, upstream.calls, "official host must pass URL policy and reach the upstream layer")
}
