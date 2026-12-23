package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

const excelBPSQualityRestoreKey = "openai_excel_bps_quality_restore"

type excelBPSQualityRestoreState struct {
	RuleID int64          `json:"rule_id"`
	Values map[string]any `json:"values"`
}

func isExcelBPSQualityPlan(plan *ScheduledTestPlan) bool {
	return plan != nil && plan.PelicanConfig != nil && plan.PelicanConfig.Quality != nil &&
		plan.PelicanConfig.Quality.Action == QualityActionEnableBPS
}

func validateExcelBPSQualityPlan(account *Account, plan *ScheduledTestPlan) error {
	if !isExcelBPSQualityPlan(plan) {
		return nil
	}
	if !QualityBPSEligible(account) {
		return fmt.Errorf("automatic BPS requires a paid OpenAI OAuth parent account")
	}
	if !isOpenAICodexStateProbePlan(plan.PelicanConfig) {
		return fmt.Errorf("automatic BPS requires the Codex state probe")
	}
	return validateQualityBPSPolicy(plan.PelicanConfig.Quality.BPS)
}

func excelBPSConsecutiveResults(results []*ScheduledTestResult, status, errorMessage string) int {
	count := 0
	for _, result := range results {
		if result == nil || result.Status != status || result.ErrorMessage != errorMessage {
			break
		}
		count++
	}
	return count
}

func (s *ScheduledTestRunnerService) applyExcelBPSQualityRule(ctx context.Context, plan *ScheduledTestPlan) error {
	if !isExcelBPSQualityPlan(plan) || s.accountTestSvc == nil || s.accountTestSvc.accountRepo == nil || s.scheduledSvc == nil {
		return nil
	}
	account, err := s.accountTestSvc.accountRepo.GetByID(ctx, plan.AccountID)
	if err != nil || !QualityBPSEligible(account) {
		return err
	}
	policy := plan.PelicanConfig.Quality.BPS
	if err := validateQualityBPSPolicy(policy); err != nil {
		return err
	}
	results, err := s.scheduledSvc.resultRepo.ListByPlanID(ctx, plan.ID, 100)
	if err != nil {
		return err
	}
	degraded := excelBPSConsecutiveResults(results, "failed", openAICodexStateDegradedError)
	usage, hasUsage := QualityUsagePercent(account.Extra, time.Now())
	if QualityBPSTrigger(policy, degraded, usage, hasUsage) != "" {
		if account.IsExcelBPSEnabled() {
			return nil
		}
		values := make(map[string]any, len(QualityBPSManagedKeys))
		for _, key := range QualityBPSManagedKeys {
			values[key] = account.Extra[key]
		}
		updates := QualityBPSExtra(policy)
		updates[ExcelBPSAuthorizationPendingKey] = account.GetCredential("client_id") != openai.ExcelClientID
		updates[ExcelBPS403DisabledAtKey] = nil
		updates[excelBPSQualityRestoreKey] = excelBPSQualityRestoreState{RuleID: plan.ID, Values: values}
		return s.accountTestSvc.accountRepo.UpdateExtra(ctx, account.ID, updates)
	}
	if !plan.PelicanConfig.Quality.AutoRestore || !account.IsExcelBPSEnabled() || QualityBPSHoldForUsage(policy, usage, hasUsage) {
		return nil
	}
	state, ok := account.Extra[excelBPSQualityRestoreKey].(map[string]any)
	if !ok || state["rule_id"] != float64(plan.ID) && state["rule_id"] != plan.ID {
		return nil
	}
	healthy := excelBPSConsecutiveResults(results, "success", "")
	if healthy < QualityBPSPassThreshold(policy) {
		return nil
	}
	values, _ := state["values"].(map[string]any)
	updates := make(map[string]any, len(QualityBPSManagedKeys)+1)
	for _, key := range QualityBPSManagedKeys {
		updates[key] = values[key]
	}
	updates[excelBPSQualityRestoreKey] = nil
	return s.accountTestSvc.accountRepo.UpdateExtra(ctx, account.ID, updates)
}
