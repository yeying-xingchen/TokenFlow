package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

type bpsQualityAccountRepo struct {
	AccountRepository
	account *Account
	updates []map[string]any
}

func (r *bpsQualityAccountRepo) GetByID(context.Context, int64) (*Account, error) {
	return r.account, nil
}

func (r *bpsQualityAccountRepo) UpdateExtra(_ context.Context, _ int64, updates map[string]any) error {
	r.updates = append(r.updates, updates)
	data, err := json.Marshal(updates)
	if err != nil {
		return err
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if r.account.Extra == nil {
		r.account.Extra = map[string]any{}
	}
	for key, value := range decoded {
		if value == nil {
			delete(r.account.Extra, key)
		} else {
			r.account.Extra[key] = value
		}
	}
	return nil
}

type bpsQualityResultRepo struct {
	ScheduledTestResultRepository
	results []*ScheduledTestResult
}

func (r *bpsQualityResultRepo) ListByPlanID(context.Context, int64, int) ([]*ScheduledTestResult, error) {
	return r.results, nil
}

func TestScheduledRunnerBPSQualityTriggerAndOwnedRestore(t *testing.T) {
	account := &Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Credentials: map[string]any{"client_id": openai.ExcelClientID}, Extra: map[string]any{"keep": true}}
	accounts := &bpsQualityAccountRepo{account: account}
	results := &bpsQualityResultRepo{}
	runner := &ScheduledTestRunnerService{
		accountTestSvc: &AccountTestService{accountRepo: accounts},
		scheduledSvc:   &ScheduledTestService{resultRepo: results},
	}
	plan := &ScheduledTestPlan{ID: 7, AccountID: 42, PelicanConfig: &PelicanTestConfig{
		QuestionKind: OpenAICodexStateProbeQuestionKind,
		Quality: &QualityPolicy{Action: QualityActionEnableBPS, AutoRestore: true, BPS: &QualityBPSPolicy{
			FailureThreshold: 2, PassThreshold: 1, Models: []string{"gpt-6-astra"},
			AutoDisableOn403: true, IgnoreEncryptedContent: true,
		}},
	}}
	results.results = []*ScheduledTestResult{{Status: "failed", ErrorMessage: openAICodexStateInconclusiveErrPrefix + ": network_error"}}
	require.NoError(t, runner.applyExcelBPSQualityRule(context.Background(), plan))
	require.Empty(t, accounts.updates)

	results.results = []*ScheduledTestResult{
		{Status: "failed", ErrorMessage: openAICodexStateDegradedError},
		{Status: "failed", ErrorMessage: openAICodexStateDegradedError},
	}
	require.NoError(t, runner.applyExcelBPSQualityRule(context.Background(), plan))
	require.Len(t, accounts.updates, 1)
	require.True(t, account.IsExcelBPSEnabledForModel("gpt-6-astra"))
	require.False(t, account.IsExcelBPSEnabledForModel("gpt-5.6-sol"))
	require.Equal(t, false, account.Extra[ExcelBPSAuthorizationPendingKey])
	require.Contains(t, account.Extra, excelBPSQualityRestoreKey)

	results.results = []*ScheduledTestResult{{Status: "success"}}
	require.NoError(t, runner.applyExcelBPSQualityRule(context.Background(), plan))
	require.Len(t, accounts.updates, 2)
	require.False(t, account.IsExcelBPSEnabled())
	require.NotContains(t, account.Extra, excelBPSQualityRestoreKey)
	require.Equal(t, true, account.Extra["keep"])
}
