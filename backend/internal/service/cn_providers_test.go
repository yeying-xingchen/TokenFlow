//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// TestCNExtraKey 验证 provider 维度的 Extra 快照键由前缀 + 后缀拼接。
func TestCNExtraKey(t *testing.T) {
	t.Parallel()
	require.Equal(t, "opencode_go_5h_used_percent", cnExtraKey(PlatformOpenCodeGo, cnExtraSuffix5hUsed))
	require.Equal(t, "opencode_go_weekly_reset_at", cnExtraKey(PlatformOpenCodeGo, cnExtraSuffixWeeklyReset))
	require.Equal(t, "cline_balance", cnExtraKey(PlatformCline, cnBalanceExtraSuffixBalance))
}

// TestCNParseF64 兼容 JSON 数值与字符串（cc-switch 与上游字段类型不一致）。
func TestCNParseF64(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		raw  any
		want float64
		ok   bool
	}{
		{"float64", float64(12.5), 12.5, true},
		{"int", 100, 100, true},
		{"numeric string", "33.3", 33.3, true},
		{"trim string", "  7  ", 7, true},
		{"non-numeric string", "abc", 0, false},
		{"nil", nil, 0, false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := cnParseF64(tc.raw)
			require.Equal(t, tc.ok, ok)
			if ok {
				require.InDelta(t, tc.want, got, 1e-9)
			}
		})
	}
}

// TestCNMillisToRFC3339 秒级（<1e12）按秒、毫秒级按毫秒处理；非正返回空串。
func TestCNMillisToRFC3339(t *testing.T) {
	t.Parallel()
	// 1700000000 秒 = 1700000000000 毫秒
	want := time.UnixMilli(1700000000000).UTC().Format(time.RFC3339)
	require.Equal(t, want, cnMillisToRFC3339(1700000000))    // 秒级
	require.Equal(t, want, cnMillisToRFC3339(1700000000000)) // 毫秒级
	require.Equal(t, "", cnMillisToRFC3339(0))               // 非正
	require.Equal(t, "", cnMillisToRFC3339(-1))
}

// TestCnnormalizeResetTime 覆盖 ISO8601 字符串 / 数字（秒、毫秒）/ 非法输入。
func TestCnnormalizeResetTime(t *testing.T) {
	t.Parallel()
	// ISO8601 字符串归一化为 RFC3339（UTC）。
	require.Equal(t, "2026-08-14T10:00:00Z", cnNormalizeResetTime("2026-08-14T10:00:00Z"))
	// 毫秒级 float64。
	require.Equal(t,
		time.UnixMilli(1700000000000).UTC().Format(time.RFC3339),
		cnNormalizeResetTime(float64(1700000000000)))
	// 非法字符串。
	require.Equal(t, "", cnNormalizeResetTime("not-a-time"))
	require.Equal(t, "", cnNormalizeResetTime(""))
}

// TestCNQuotaExtraUpdates 验证 tier 列表落 Extra 快照键的 provider 前缀与窗口映射。
func TestCNQuotaExtraUpdates(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 14, 0, 0, 0, 0, time.UTC)
	tiers := []CNQuotaTier{
		{Window: "5h", UsedPercent: 40, ResetAt: "2026-08-14T15:00:00Z"},
		{Window: "weekly", UsedPercent: 60, ResetAt: "2026-08-18T00:00:00Z"},
	}
	updates := cnQuotaExtraUpdates(PlatformOpenCodeGo, tiers, now)
	require.Equal(t, 40.0, updates["opencode_go_5h_used_percent"])
	require.Equal(t, "2026-08-14T15:00:00Z", updates["opencode_go_5h_reset_at"])
	require.Equal(t, 60.0, updates["opencode_go_weekly_used_percent"])
	require.Equal(t, "2026-08-18T00:00:00Z", updates["opencode_go_weekly_reset_at"])
	require.Equal(t, now.Format(time.RFC3339), updates["opencode_go_usage_updated_at"])
}

// 缺席窗口必须显式写 nil：extra 走 JSONB 合并（`extra || $1`），只"不写"会保留
// 旧值。旧套餐 → 新套餐（月度）切换后 weekly 不再上报，不清理就会把切换前
// 的用量永久冻结在快照里（生产实测冻结 13 天）。
func TestCNQuotaExtraUpdatesClearsAbsentWindows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	tiers := []CNQuotaTier{
		{Window: "5h", UsedPercent: 10, ResetAt: "2026-11-13T16:10:29Z"},
		{Window: "monthly", UsedPercent: 65.64, ResetAt: "2026-11-26T00:00:00Z"},
	}
	updates := cnQuotaExtraUpdates(PlatformOpenCodeGo, tiers, now)
	clearAbsentCNQuotaWindows(PlatformOpenCodeGo, tiers, updates)

	value, present := updates["opencode_go_weekly_used_percent"]
	require.True(t, present, "缺席的 weekly 必须显式出现在更新里")
	require.Nil(t, value)
	_, resetPresent := updates["opencode_go_weekly_reset_at"]
	require.True(t, resetPresent)

	require.Equal(t, 10.0, updates["opencode_go_5h_used_percent"])
	require.Equal(t, 65.64, updates["opencode_go_monthly_used_percent"])
	require.Equal(t, "2026-11-26T00:00:00Z", updates["opencode_go_monthly_reset_at"])
}

func TestParseOpenCodeGoUsageTiers(t *testing.T) {
	t.Parallel()
	body := []byte(`{
		"usage": {
			"rolling": {"percent": 12.5, "resetsAt": "2026-09-07T12:00:00Z"},
			"weekly": {"percent": 40, "resetsAt": "2026-09-10T00:00:00Z"},
			"monthly": {"percent": 22.2, "resetsAt": "2026-10-01T00:00:00Z"}
		}
	}`)
	tiers := parseOpenCodeGoUsageTiers(body)
	require.Len(t, tiers, 3)
	require.Equal(t, "5h", tiers[0].Window)
	require.Equal(t, 12.5, tiers[0].UsedPercent)
	require.Equal(t, "2026-09-07T12:00:00Z", tiers[0].ResetAt)
	require.Equal(t, "weekly", tiers[1].Window)
	require.Equal(t, 40.0, tiers[1].UsedPercent)
	require.Equal(t, "monthly", tiers[2].Window)
	require.InDelta(t, 22.2, tiers[2].UsedPercent, 0.001)

	updates := cnQuotaExtraUpdates(PlatformOpenCodeGo, tiers, time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC))
	require.Equal(t, 12.5, updates["opencode_go_5h_used_percent"])
	require.Equal(t, 40.0, updates["opencode_go_weekly_used_percent"])
	require.Equal(t, 22.2, updates["opencode_go_monthly_used_percent"])
	require.Equal(t, "2026-10-01T00:00:00Z", updates["opencode_go_monthly_reset_at"])

	require.Empty(t, parseOpenCodeGoUsageTiers([]byte(`{"ok":true}`)))
}

// TestCNProviderResponseIndicatesInsufficientBalance 覆盖中英文余额不足文案与否定用例。
func TestCNProviderResponseIndicatesInsufficientBalance(t *testing.T) {
	t.Parallel()
	positive := []string{
		`{"error":{"message":"余额不足"}}`,
		`{"error":{"message":"Insufficient balance"}}`,
		`{"code":"insufficient_credit"}`,
		`"balance is not enough"`,
		`"no enough balance"`,
	}
	for _, body := range positive {
		require.True(t, cnProviderResponseIndicatesInsufficientBalance([]byte(body)), body)
	}
	negative := []string{
		`{"error":{"message":"rate limit exceeded"}}`,
		`{"error":{"message":"quota exhausted"}}`,
		``,
	}
	for _, body := range negative {
		require.False(t, cnProviderResponseIndicatesInsufficientBalance([]byte(body)), body)
	}
}

// TestCNBalanceLowReason 验证稳定前缀（供周期检测任务识别并清除）。
func TestCNBalanceLowReason(t *testing.T) {
	t.Parallel()
	require.Equal(t, "cn_balance_low: upstream said x",
		cnBalanceLowReason("upstream said x"))
	require.Equal(t, "cn_balance_low: 余额不足，账号临时停调",
		cnBalanceLowReason("   "))
	require.True(t, len(cnBalanceLowReason("")) > len(cnBalanceLowReasonPrefix))
}

// TestCNProviderThresholdCandidates 从 Extra 快照读取 5h / weekly 候选。
func TestCNProviderThresholdCandidates(t *testing.T) {
	t.Parallel()
	account := &Account{
		Platform: PlatformOpenCodeGo,
		Extra: map[string]any{
			"opencode_go_5h_used_percent":     90.0,
			"opencode_go_5h_reset_at":         "2026-08-14T15:00:00Z",
			"opencode_go_weekly_used_percent": 50.0,
			"opencode_go_weekly_reset_at":     "2026-08-18T00:00:00Z",
		},
	}
	cands := cnProviderThresholdCandidates(account, PlatformOpenCodeGo)
	// 仅返回非 nil 候选（两窗口均存在 → 2 条）。
	var present []*accountSchedulingThresholdCandidate
	for _, c := range cands {
		if c != nil {
			present = append(present, c)
		}
	}
	require.Len(t, present, 2)

	// 缺少 used 键的窗口不产生候选。
	partial := &Account{
		Platform: PlatformOpenCodeGo,
		Extra:    map[string]any{"opencode_go_5h_reset_at": "2026-08-14T15:00:00Z"}, // 无 used_percent
	}
	require.Empty(t, filterNil(cnProviderThresholdCandidates(partial, PlatformOpenCodeGo)))

	// 空 Extra / nil account 安全返回。
	require.Empty(t, filterNil(cnProviderThresholdCandidates(&Account{Platform: PlatformOpenCodeGo}, PlatformOpenCodeGo)))
}

func filterNil(cands []*accountSchedulingThresholdCandidate) []*accountSchedulingThresholdCandidate {
	var out []*accountSchedulingThresholdCandidate
	for _, c := range cands {
		if c != nil {
			out = append(out, c)
		}
	}
	return out
}

// TestEvaluateAccountSchedulingThreshold_OpenCodeGoPlan 集成验证：OpenCode Go 账号
// 5h 用量超阈值且窗口未重置 → 主动停调至 5h 重置点。
func TestEvaluateAccountSchedulingThreshold_OpenCodeGoPlan(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	reset := now.Add(3 * time.Hour)
	account := &Account{
		Platform: PlatformOpenCodeGo,
		Extra: map[string]any{
			"opencode_go_5h_used_percent":     90.0,
			"opencode_go_5h_reset_at":         reset.Format(time.RFC3339),
			"opencode_go_weekly_used_percent": 30.0,
			"opencode_go_weekly_reset_at":     now.Add(7 * 24 * time.Hour).Format(time.RFC3339),
		},
	}
	decision := EvaluateAccountSchedulingThreshold(account, map[string]int{PlatformOpenCodeGo: 80}, now)
	require.True(t, decision.ShouldPause)
	require.Equal(t, PlatformOpenCodeGo, decision.Platform)
	require.Equal(t, "5h", decision.Window)
	require.InDelta(t, 90.0, decision.UsedPercent, 1e-9)
	require.NotNil(t, decision.Until)
	require.True(t, reset.Equal(*decision.Until))
}

// TestEvaluateAccountSchedulingThreshold_CNWindowResetSkipped 窗口已重置（reset<=now）
// 或用量低于阈值 → 不停调（candidateMatchesThreshold 要求 until.After(now)）。
func TestEvaluateAccountSchedulingThreshold_CNWindowResetSkipped(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	// 重置时间已过。
	expired := &Account{
		Platform: PlatformOpenCodeGo,
		Extra: map[string]any{
			"opencode_go_5h_used_percent": 99.0,
			"opencode_go_5h_reset_at":     now.Add(-1 * time.Hour).Format(time.RFC3339),
		},
	}
	require.False(t, EvaluateAccountSchedulingThreshold(expired, map[string]int{PlatformOpenCodeGo: 80}, now).ShouldPause)

	// 用量低于阈值。
	low := &Account{
		Platform: PlatformOpenCodeGo,
		Extra: map[string]any{
			"opencode_go_5h_used_percent": 20.0,
			"opencode_go_5h_reset_at":     now.Add(3 * time.Hour).Format(time.RFC3339),
		},
	}
	require.False(t, EvaluateAccountSchedulingThreshold(low, map[string]int{PlatformOpenCodeGo: 80}, now).ShouldPause)
}

// TestCNProviderQuotaSnapshotReset Coding Plan 429 冷却：取快照中最早的「仍在未来」窗口重置点。
func TestCNProviderQuotaSnapshotReset(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)
	future5h := now.Add(2 * time.Hour)
	futureWeekly := now.Add(3 * 24 * time.Hour)
	pastWeekly := now.Add(-24 * time.Hour)

	// 5h 在未来、weekly 已过期 → 返回 5h。
	account := &Account{
		Platform:    PlatformOpenCodeGo,
		Credentials: map[string]any{"account_mode": AccountModeGo},
		Extra: map[string]any{
			"opencode_go_5h_reset_at":     future5h.Format(time.RFC3339),
			"opencode_go_weekly_reset_at": pastWeekly.Format(time.RFC3339),
		},
	}
	got := cnProviderQuotaSnapshotReset(account, now)
	require.NotNil(t, got)
	require.True(t, future5h.Equal(*got))

	// 两窗口均在未来 → 取较早者（429 多由 5h 窗口触发，避免冷却到 weekly 重置）。
	both := &Account{
		Platform:    PlatformOpenCodeGo,
		Credentials: map[string]any{"account_mode": AccountModeGo},
		Extra: map[string]any{
			"opencode_go_5h_reset_at":     future5h.Format(time.RFC3339),
			"opencode_go_weekly_reset_at": futureWeekly.Format(time.RFC3339),
		},
	}
	gotBoth := cnProviderQuotaSnapshotReset(both, now)
	require.NotNil(t, gotBoth)
	require.True(t, future5h.Equal(*gotBoth))

	// 两窗口均过期 → nil。
	expired := &Account{
		Platform:    PlatformOpenCodeGo,
		Credentials: map[string]any{"account_mode": AccountModeGo},
		Extra: map[string]any{
			"opencode_go_5h_reset_at":     pastWeekly.Format(time.RFC3339),
			"opencode_go_weekly_reset_at": pastWeekly.Format(time.RFC3339),
		},
	}
	require.Nil(t, cnProviderQuotaSnapshotReset(expired, now))

	// 已退休账号的旧快照不能触发新的停调。
	require.Nil(t, cnProviderQuotaSnapshotReset(&Account{Platform: PlatformDeepseek, Extra: map[string]any{"deepseek_5h_reset_at": future5h.Format(time.RFC3339)}}, now))
}

func TestNormalizeOpenAICompatiblePlatform_SchedulerExactMatch(t *testing.T) {
	t.Parallel()
	require.Equal(t, PlatformGrok, NormalizeOpenAICompatiblePlatform(PlatformGrok))
	require.Equal(t, PlatformOpenCodeGo, NormalizeOpenAICompatiblePlatform(PlatformOpenCodeGo))
	// ollama_cloud 同样保留原值：归一为 openai 会让 ollama_cloud 分组查 openai
	// 候选桶 → 静默空池（调度不到账号）。
	require.Equal(t, PlatformOllamaCloud, NormalizeOpenAICompatiblePlatform(PlatformOllamaCloud))
	// 其他平台（含空、anthropic、未知）一律归一为 openai。
	require.Equal(t, PlatformOpenAI, NormalizeOpenAICompatiblePlatform(""))
	require.Equal(t, PlatformOpenAI, NormalizeOpenAICompatiblePlatform(PlatformAnthropic))
	require.Equal(t, PlatformOpenAI, NormalizeOpenAICompatiblePlatform("something-else"))
}

func TestGetOpenAIProtocolAPIKey_Aggregators(t *testing.T) {
	t.Parallel()

	// 非 APIKey 类型的聚合商 账号不返回密钥
	notAPIKey := &Account{
		Platform:    PlatformOpenCodeGo,
		Type:        AccountTypeOAuth,
		Credentials: map[string]any{"api_key": "sk-leak"},
	}
	require.Equal(t, "", notAPIKey.GetOpenAIProtocolAPIKey())

	// openai 原生账号行为不变
	openai := &Account{
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-openai"},
	}
	require.Equal(t, "sk-openai", openai.GetOpenAIProtocolAPIKey())

	openCodeGo := &Account{
		Platform:    PlatformOpenCodeGo,
		Type:        AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-opencode-go"},
	}
	require.Equal(t, "sk-opencode-go", openCodeGo.GetOpenAIProtocolAPIKey())
	require.False(t, openCodeGo.IsOpenAIApiKey())
}

func TestBuildUpstreamModelsRequest_OpenCode(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: &config.Config{}}
	cases := []struct {
		name     string
		platform string
		mode     string
		wantURL  string
	}{
		{"opencode go", PlatformOpenCodeGo, AccountModeGo, "https://opencode.ai/zen/go/v1/models"},
		{"opencode zen", PlatformOpenCodeGo, AccountModeZen, "https://opencode.ai/zen/v1/models"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			creds := map[string]any{"api_key": "sk-test"}
			if tc.mode != "" {
				creds["account_mode"] = tc.mode
			}
			account := &Account{ID: 1, Platform: tc.platform, Type: AccountTypeAPIKey, Credentials: creds}
			req, err := svc.buildUpstreamModelsRequest(context.Background(), account)
			require.NoError(t, err)
			require.Equal(t, tc.wantURL, req.URL.String())
			require.Equal(t, "Bearer sk-test", req.Header.Get("Authorization"))
		})
	}
}

func TestGetAPIProtocol(t *testing.T) {
	t.Parallel()

	mk := func(platform, protocol string) *Account {
		creds := map[string]any{"api_key": "sk-test"}
		if protocol != "" {
			creds["api_protocol"] = protocol
		}
		return &Account{Platform: platform, Type: AccountTypeAPIKey, Credentials: creds}
	}

	require.Equal(t, APIProtocolChatCompletions, (&Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}).GetAPIProtocol(), "标准 OpenAI 账号")
	require.Equal(t, APIProtocolAdaptive, mk(PlatformOpenCodeGo, "").GetAPIProtocol(), "opencode go 默认 adaptive")
	require.Equal(t, APIProtocolResponses, mk(PlatformOpenCodeGo, APIProtocolResponses).GetAPIProtocol())
	require.Equal(t, APIProtocolAdaptive, mk(PlatformOllamaCloud, "").GetAPIProtocol(), "ollama cloud 默认 adaptive")
	require.Equal(t, APIProtocolResponses, mk(PlatformOllamaCloud, APIProtocolResponses).GetAPIProtocol(), "ollama cloud 原生 Responses 端点，显式 responses 不被吞成 adaptive")
}

func TestSupportsNativeCNResponses(t *testing.T) {
	t.Parallel()
	require.True(t, (&Account{Platform: PlatformOpenCodeGo}).SupportsNativeCNResponses())
	require.True(t, (&Account{Platform: PlatformOllamaCloud, Type: AccountTypeAPIKey}).SupportsNativeCNResponses(), "ollama cloud 有原生 /v1/responses 端点")
	require.False(t, (&Account{Platform: PlatformCline}).SupportsNativeCNResponses())
	require.False(t, (&Account{Platform: PlatformOpenAI}).SupportsNativeCNResponses())
}

func TestAdaptiveProtocolBaseURLs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		platform      string
		mode          string
		wantChat      string
		wantAnthropic string
		wantResponses string
	}{
		{"opencode go", PlatformOpenCodeGo, AccountModeGo, DefaultOpenCodeGoBaseURL, DefaultOpenCodeGoAnthropicBaseURL, DefaultOpenCodeGoBaseURL},
		{"opencode zen", PlatformOpenCodeGo, AccountModeZen, DefaultOpenCodeZenBaseURL, DefaultOpenCodeZenAnthropicBaseURL, DefaultOpenCodeZenBaseURL},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{Platform: tc.platform, Type: AccountTypeAPIKey, Credentials: map[string]any{
				"api_protocol": APIProtocolAdaptive,
				"account_mode": tc.mode,
			}}
			require.Equal(t, tc.wantChat, account.GetCNProtocolBaseURL(APIProtocolChatCompletions))
			require.Equal(t, tc.wantAnthropic, account.GetCNProtocolBaseURL(APIProtocolAnthropic))
			require.Equal(t, tc.wantResponses, account.GetCNProtocolBaseURL(APIProtocolResponses))
			require.Equal(t, tc.wantAnthropic, account.GetAnthropicProtocolBaseURL())
		})
	}
}

func TestAdaptiveProtocolBaseURLOverrides(t *testing.T) {
	t.Parallel()

	account := &Account{Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"api_protocol": APIProtocolAdaptive,
		"base_url":     "https://legacy-chat.example.com",
		"api_base_urls": map[string]any{
			APIProtocolChatCompletions: "https://chat.example.com",
			APIProtocolAnthropic:       "https://anthropic.example.com",
			APIProtocolResponses:       "https://responses.example.com",
		},
	}}

	require.Equal(t, "https://chat.example.com", account.GetOpenAIBaseURL())
	require.Equal(t, "https://chat.example.com", account.GetCNProtocolBaseURL(APIProtocolChatCompletions))
	require.Equal(t, "https://anthropic.example.com", account.GetAnthropicProtocolBaseURL())
	require.Equal(t, "https://responses.example.com", account.GetCNProtocolBaseURL(APIProtocolResponses))
}

// TestAnthropicProtocolBaseURL 验证 Anthropic 协议默认端点与协议感知的
// OpenAI 格式 base 回退。
func TestAnthropicProtocolBaseURL(t *testing.T) {
	t.Parallel()

	// 默认端点（按供应商 × 模式）
	require.Equal(t, DefaultOpenCodeGoAnthropicBaseURL, (&Account{
		Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolAnthropic, "account_mode": AccountModeGo},
	}).GetAnthropicProtocolBaseURL())
	// 凭证 base_url 覆盖默认值
	require.Equal(t, "https://custom.example.com/anthropic", (&Account{
		Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolAnthropic, "base_url": "https://custom.example.com/anthropic"},
	}).GetAnthropicProtocolBaseURL())

	// 非 Anthropic 协议返回空串
	require.Empty(t, (&Account{
		Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolChatCompletions},
	}).GetAnthropicProtocolBaseURL())
}

// TestGetOpenAIFormatBaseURL_ProtocolAware anthropic 协议账号的凭证 base_url
// 指向 Anthropic 端点，OpenAI 格式路径（模型同步等）必须回退到 CC 默认 base。
func TestGetOpenAIFormatBaseURL_ProtocolAware(t *testing.T) {
	t.Parallel()

	goAnthropic := &Account{
		Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_protocol": APIProtocolAnthropic,
			"account_mode": AccountModeGo,
			"base_url":     DefaultOpenCodeGoAnthropicBaseURL,
		},
	}
	require.Equal(t, DefaultOpenCodeGoBaseURL, goAnthropic.GetOpenAIFormatBaseURL())

	// chat_completions 协议下行为不变（凭证 base_url 原样返回）
	ccAccount := &Account{
		Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolChatCompletions, "base_url": "https://ds-relay.example.com"},
	}
	require.Equal(t, "https://ds-relay.example.com", ccAccount.GetOpenAIFormatBaseURL())
}

// TestBuildUpstreamModelsRequest_AnthropicProtocol 模型同步使用协议感知 base。
func TestBuildUpstreamModelsRequest_AnthropicProtocol(t *testing.T) {
	t.Parallel()
	svc := &AccountTestService{cfg: &config.Config{}}
	account := &Account{
		ID: 1, Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":      "sk-test",
			"api_protocol": APIProtocolAnthropic,
			"base_url":     DefaultOpenCodeGoAnthropicBaseURL,
		},
	}
	req, err := svc.buildUpstreamModelsRequest(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "https://opencode.ai/zen/go/v1/models", req.URL.String())
}

func TestNormalizeStatelessProviderResponsesRequestBody(t *testing.T) {
	t.Parallel()

	goResponses := &Account{
		Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolResponses},
	}
	body := []byte(`{"model":"gpt-5.4","store":true,"previous_response_id":"resp_123","input":"hi"}`)
	normalized, err := normalizeDeepSeekResponsesRequestBody(goResponses, body)
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(normalized, "store").Bool())
	require.False(t, gjson.GetBytes(normalized, "previous_response_id").Exists())
	require.Equal(t, "gpt-5.4", gjson.GetBytes(normalized, "model").String())

	goAdaptive := &Account{
		Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolAdaptive},
	}
	adaptiveNormalized, err := normalizeDeepSeekResponsesRequestBody(goAdaptive, body)
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(adaptiveNormalized, "store").Bool())
	require.False(t, gjson.GetBytes(adaptiveNormalized, "previous_response_id").Exists())

	mediaBody := []byte(`{"model":"gpt-5.4","store":true,"input":[{"type":"function_call","call_id":"call_image","name":"view_image","arguments":"{}"},{"type":"function_call_output","call_id":"call_image","output":[{"type":"input_image","image_url":"data:image/png;base64,AQID"}]}]}`)
	mediaNormalized, err := normalizeDeepSeekResponsesRequestBody(goResponses, mediaBody)
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(mediaNormalized, "store").Bool())
	require.Equal(t, gjson.String, gjson.GetBytes(mediaNormalized, "input.1.output").Type)
	require.NotContains(t, gjson.GetBytes(mediaNormalized, "input.1.output").String(), "data:image/png")
	require.Equal(t, "message", gjson.GetBytes(mediaNormalized, "input.2.type").String())
	require.Equal(t, "user", gjson.GetBytes(mediaNormalized, "input.2.role").String())
	require.Equal(t, "input_image", gjson.GetBytes(mediaNormalized, "input.2.content.1.type").String())
	require.Equal(t, "data:image/png;base64,AQID", gjson.GetBytes(mediaNormalized, "input.2.content.1.image_url").String())

	// 非 responses 协议（OpenCode Chat 账号）原样返回
	goChat := &Account{Platform: PlatformOpenCodeGo, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_protocol": APIProtocolChatCompletions}}
	untouched, err := normalizeDeepSeekResponsesRequestBody(goChat, body)
	require.NoError(t, err)
	require.Equal(t, string(body), string(untouched))

	// openai 账号原样返回
	openai := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	untouched, err = normalizeDeepSeekResponsesRequestBody(openai, body)
	require.NoError(t, err)
	require.Equal(t, string(body), string(untouched))

	// ollama cloud adaptive（原生 non-stateful /v1/responses）：
	// store=false + 剥离 previous_response_id。
	ollamaAdaptive := &Account{
		Platform: PlatformOllamaCloud, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolAdaptive},
	}
	ollamaNormalized, err := normalizeDeepSeekResponsesRequestBody(ollamaAdaptive, body)
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(ollamaNormalized, "store").Bool())
	require.False(t, gjson.GetBytes(ollamaNormalized, "previous_response_id").Exists())

	// ollama cloud + conversation：显式报错（无状态端点不支持服务端状态字段），
	// body 必须保持原样——不是静默剥离。
	conversationBody := []byte(`{"model":"gpt-oss:120b-cloud","conversation":"conv_x","input":"hi"}`)
	rejected, err := normalizeDeepSeekResponsesRequestBody(ollamaAdaptive, conversationBody)
	require.Error(t, err)
	require.Contains(t, err.Error(), "conversation")
	require.Equal(t, string(conversationBody), string(rejected), "conversation 字段不得被剥离")

	// conversation 与 previous_response_id 并存时同样报错，不做部分清洗。
	mixed := []byte(`{"model":"gpt-5.4","store":true,"previous_response_id":"resp_1","conversation":"conv_x","input":"hi"}`)
	rejected, err = normalizeDeepSeekResponsesRequestBody(goResponses, mixed)
	require.Error(t, err)
	require.Equal(t, string(mixed), string(rejected))

	// 无 conversation 时 err 恒为 nil（存量剥离语义不受签名变化影响）。
	_, err = normalizeDeepSeekResponsesRequestBody(goAdaptive, body)
	require.NoError(t, err)

	// 门禁只对原生 Responses 账号生效：Cline（无 Responses 端点）带
	// conversation 原样返回、无错误。
	cline := &Account{
		Platform: PlatformCline, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolAdaptive},
	}
	untouched, err = normalizeDeepSeekResponsesRequestBody(cline, conversationBody)
	require.NoError(t, err)
	require.Equal(t, string(conversationBody), string(untouched))
}

// Ollama Cloud 中转地址可经 extra 覆写鉴权方案，默认保持 x-api-key。
func TestGetAnthropicAPIKeyAuthScheme_OllamaRelay(t *testing.T) {
	t.Parallel()

	account := &Account{
		Platform: PlatformOllamaCloud, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_protocol": APIProtocolAnthropic, "base_url": "https://relay.example"},
	}
	require.Equal(t, AnthropicAPIKeyAuthSchemeXAPIKey, account.GetAnthropicAPIKeyAuthScheme())

	account.Extra = map[string]any{"anthropic_apikey_auth_scheme": "authorization_bearer"}
	require.Equal(t, AnthropicAPIKeyAuthSchemeAuthorizationBearer, account.GetAnthropicAPIKeyAuthScheme())
}
