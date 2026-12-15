package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetCodingPlanProvider_RejectsRetiredEndpoints(t *testing.T) {
	for _, tc := range []struct {
		platform string
		baseURL  string
	}{
		{PlatformKimi, "https://api.kimi.com/coding/v1"},
		{PlatformKimi, "https://api.kimi.ai/coding"},
		{PlatformDeepseek, "https://api.deepseek.com"},
		{PlatformZhipu, "https://open.bigmodel.cn/api/coding/paas/v4"},
		{PlatformZhipu, "https://api.z.ai/api/coding/paas/v4"},
		{PlatformMiniMax, "https://api.minimax.io/v1"},
		{PlatformMiniMax, "https://api.minimaxi.com/v1"},
		{PlatformMiniMax, "https://api.minimax.com/v1"},
	} {
		t.Run(tc.baseURL, func(t *testing.T) {
			account := codingAccount(tc.platform)
			account.Credentials["base_url"] = tc.baseURL
			require.Empty(t, account.GetCodingPlanProvider())
			requireReason(t, validateCodingPlanAccount(account), "CN_QUOTA_INVALID_PLATFORM")
		})
	}
}
