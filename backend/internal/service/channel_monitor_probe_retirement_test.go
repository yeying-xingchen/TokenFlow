//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type channelMonitorRuntimeStub struct {
	rt ChannelMonitorRuntime
}

func (s channelMonitorRuntimeStub) GetChannelMonitorRuntime(context.Context) ChannelMonitorRuntime {
	return s.rt
}

func TestRunCheck_ModeV2NeverProbes(t *testing.T) {
	svc := NewChannelMonitorService(nil, nil)
	svc.SetRuntimeReader(channelMonitorRuntimeStub{rt: ChannelMonitorRuntime{
		Enabled: true,
		Mode:    ChannelMonitorModeV2,
	}})

	results, err := svc.RunCheck(context.Background(), 1)
	require.ErrorIs(t, err, ErrChannelMonitorActiveProbesRetired)
	require.Nil(t, results)
}

func TestRunCheck_DisabledReturnsDisabled(t *testing.T) {
	svc := NewChannelMonitorService(nil, nil)
	svc.SetRuntimeReader(channelMonitorRuntimeStub{rt: ChannelMonitorRuntime{
		Enabled: false,
		Mode:    ChannelMonitorModeV1,
	}})

	_, err := svc.RunCheck(context.Background(), 1)
	require.ErrorIs(t, err, ErrChannelMonitorDisabled)
}

func TestRunCheck_NilRuntimeReaderFailsClosedAsV2(t *testing.T) {
	svc := NewChannelMonitorService(nil, nil)
	// No SetRuntimeReader → probeRuntime defaults to mode=v2 (retired).
	_, err := svc.RunCheck(context.Background(), 1)
	require.ErrorIs(t, err, ErrChannelMonitorActiveProbesRetired)
}

func TestNormalizeChannelMonitorMode(t *testing.T) {
	require.Equal(t, ChannelMonitorModeV1, normalizeChannelMonitorMode(""))
	require.Equal(t, ChannelMonitorModeV1, normalizeChannelMonitorMode("v1"))
	require.Equal(t, ChannelMonitorModeV2, normalizeChannelMonitorMode("v2"))
	require.Equal(t, ChannelMonitorModeV1, normalizeChannelMonitorMode("invalid"))
	require.Equal(t, ChannelMonitorModeV1, normalizeChannelMonitorMode(" V1 "))
}

func TestChannelMonitorRuntimeActiveProbesAllowed(t *testing.T) {
	require.False(t, (ChannelMonitorRuntime{Enabled: false, Mode: ChannelMonitorModeV1}).ActiveProbesAllowed())
	require.True(t, (ChannelMonitorRuntime{Enabled: true, Mode: ChannelMonitorModeV1}).ActiveProbesAllowed())
	require.False(t, (ChannelMonitorRuntime{Enabled: true, Mode: ChannelMonitorModeV2}).ActiveProbesAllowed())
	require.True(t, (ChannelMonitorRuntime{Enabled: true, Mode: ChannelMonitorModeV2}).PassiveAggregationAllowed())
}

func (r *quotaModeRepoStub) ListEnabled(context.Context) ([]*ChannelMonitor, error) {
	return []*ChannelMonitor{r.monitor, {ID: 2, Provider: MonitorProviderOpenAI, PrimaryModel: "gpt-5", APIKey: "OLD:test"}}, nil
}

func TestChannelMonitor_RetiredTargetsCannotRunOrBeCopied(t *testing.T) {
	ctx := context.Background()
	for _, platform := range []string{PlatformKimi, PlatformDeepseek, PlatformMiniMax, PlatformZhipu} {
		t.Run(platform, func(t *testing.T) {
			require.False(t, providerSupportsProbe(platform))
			require.NotContains(t, providerAdapters, platform)
			require.ErrorIs(t, validateCreateParams(ChannelMonitorCreateParams{Provider: platform}), ErrChannelMonitorInvalidProvider)
			for _, mode := range []string{MonitorCheckModeQuota, MonitorCheckModeProbe, MonitorCheckModeQuotaProbe} {
				repo := &quotaModeRepoStub{monitor: &ChannelMonitor{ID: 1, Provider: platform, CheckMode: mode, Enabled: true, APIKey: "OLD:test"}}
				svc := newQuotaModeService(repo)
				old, err := svc.Get(ctx, 1)
				require.NoError(t, err)
				require.Equal(t, platform, old.Provider)
				_, err = svc.Duplicate(ctx, 1, 7, "", "")
				require.ErrorIs(t, err, ErrChannelMonitorInvalidProvider)
				active, err := svc.ListEnabledMonitors(ctx)
				require.NoError(t, err)
				require.Len(t, active, 1)
				require.Equal(t, int64(2), active[0].ID)
				_, err = svc.RunCheck(ctx, 1)
				require.ErrorIs(t, err, ErrChannelMonitorInvalidProvider)
				require.Empty(t, repo.history)
			}
		})
	}
}

func TestChannelMonitor_BlocksRetiredModelsBeforeProbe(t *testing.T) {
	for _, monitor := range []*ChannelMonitor{
		{PrimaryModel: "openrouter/moonshotai/kimi-k2:free"},
		{PrimaryModel: "gpt-5", ExtraModels: []string{"glm-5"}},
		{PrimaryModel: "gpt-5", BodyOverrideMode: MonitorBodyOverrideModeReplace, BodyOverride: map[string]any{"model": "qwen3"}},
	} {
		monitor.ID = 1
		monitor.Provider = MonitorProviderOpenAI
		monitor.APIKey = "OLD:test"
		repo := &quotaModeRepoStub{monitor: monitor}
		svc := newQuotaModeService(repo)
		_, err := svc.RunCheck(context.Background(), 1)
		require.ErrorIs(t, err, errRetiredModel)
		require.Empty(t, repo.history)
		require.ErrorIs(t, validateCreateParams(ChannelMonitorCreateParams{Provider: monitor.Provider, PrimaryModel: monitor.PrimaryModel, ExtraModels: monitor.ExtraModels, BodyOverrideMode: monitor.BodyOverrideMode, BodyOverride: monitor.BodyOverride}), errRetiredModel)
	}
}
