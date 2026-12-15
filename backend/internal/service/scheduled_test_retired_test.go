//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type retiredScheduledTestRepo struct {
	ScheduledTestPlanRepository
	updated bool
}

func (r *retiredScheduledTestRepo) Update(_ context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	r.updated = true
	return plan, nil
}

func TestScheduledTest_RetiredTargetsNeverProbed(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		platform string
		model    string
		want     error
	}{
		{PlatformKimi, "", errRetiredPlatform},
		{PlatformZhipu, "gpt-5", errRetiredPlatform},
		{PlatformMiniMax, "gpt-5", errRetiredPlatform},
		{PlatformDeepseek, "gpt-5", errRetiredPlatform},
		{PlatformOpenCodeGo, "deepseek-v4-flash", errRetiredModel},
		{PlatformOpenAI, "openrouter/moonshotai/kimi-k2:free", errRetiredModel},
		{PlatformOllamaCloud, "alias", errRetiredModel},
		{PlatformOpenCodeGo, "alias", errRetiredModel},
	} {
		t.Run(tc.platform+"/"+tc.model, func(t *testing.T) {
			account := paygAccount(tc.platform)
			account.Credentials["model_mapping"] = map[string]any{"alias": "minimax-m3"}
			probe, upstream := adaptiveCNAccountTestService(account)
			plans := &retiredScheduledTestRepo{}
			svc := NewScheduledTestService(plans, nil, probe.accountRepo)
			plan := &ScheduledTestPlan{ID: 1, AccountID: account.ID, ModelID: tc.model, CronExpression: "*/5 * * * *", Enabled: true}
			_, err := svc.CreatePlan(ctx, plan)
			require.ErrorIs(t, err, tc.want)
			_, err = svc.UpdatePlan(ctx, plan)
			require.ErrorIs(t, err, tc.want)
			require.False(t, plans.updated)
			plan.Enabled = false
			_, err = svc.UpdatePlan(ctx, plan)
			require.NoError(t, err)
			require.True(t, plans.updated)
			c, _ := newTestContext()
			require.ErrorContains(t, probe.TestAccountConnection(c, account.ID, tc.model, "", ""), "retired")
			result, err := probe.RunTestBackground(ctx, account.ID, tc.model)
			require.NoError(t, err)
			require.Equal(t, "failed", result.Status)
			require.Contains(t, result.ErrorMessage, "retired")
			require.Empty(t, upstream.requests)
		})
	}
}
