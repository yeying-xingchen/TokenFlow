package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

var scheduledTestCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// ScheduledTestService provides CRUD operations for scheduled test plans and results.
type ScheduledTestService struct {
	accounts   AccountRepository
	planRepo   ScheduledTestPlanRepository
	resultRepo ScheduledTestResultRepository
}

// NewScheduledTestService creates a new ScheduledTestService.
func NewScheduledTestService(
	planRepo ScheduledTestPlanRepository,
	resultRepo ScheduledTestResultRepository,
	accounts AccountRepository,
) *ScheduledTestService {
	return &ScheduledTestService{
		accounts:   accounts,
		planRepo:   planRepo,
		resultRepo: resultRepo,
	}
}

func (s *ScheduledTestService) validateTarget(ctx context.Context, plan *ScheduledTestPlan) error {
	account, err := s.accounts.GetByID(ctx, plan.AccountID)
	if err != nil {
		return err
	}
	if err := validateAccountTestTarget(account, plan.ModelID); err != nil {
		return err
	}
	return validateExcelBPSQualityPlan(account, plan)
}

// CreatePlan validates the cron expression, computes next_run_at, and persists the plan.
func (s *ScheduledTestService) CreatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	nextRun, err := nextPlanRun(plan, time.Now())
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	if err := s.validateTarget(ctx, plan); err != nil {
		return nil, err
	}
	plan.NextRunAt = &nextRun

	if plan.MaxResults <= 0 {
		plan.MaxResults = 50
	}

	return s.planRepo.Create(ctx, plan)
}

// GetPlan retrieves a plan by ID.
func (s *ScheduledTestService) GetPlan(ctx context.Context, id int64) (*ScheduledTestPlan, error) {
	return s.planRepo.GetByID(ctx, id)
}

// ListPlansByAccount returns all plans for a given account.
func (s *ScheduledTestService) ListPlansByAccount(ctx context.Context, accountID int64) ([]*ScheduledTestPlan, error) {
	return s.planRepo.ListByAccountID(ctx, accountID)
}

// UpdatePlan validates cron and updates the plan.
func (s *ScheduledTestService) UpdatePlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestPlan, error) {
	nextRun, err := nextPlanRun(plan, time.Now())
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	if plan.Enabled {
		if err := s.validateTarget(ctx, plan); err != nil {
			return nil, err
		}
	}
	plan.NextRunAt = &nextRun

	return s.planRepo.Update(ctx, plan)
}

// DeletePlan removes a plan and its results (via CASCADE).
func (s *ScheduledTestService) DeletePlan(ctx context.Context, id int64) error {
	return s.planRepo.Delete(ctx, id)
}

// ListResults returns the most recent results for a plan.
func (s *ScheduledTestService) ListResults(ctx context.Context, planID int64, limit int) ([]*ScheduledTestResult, error) {
	if limit <= 0 {
		limit = 50
	}
	return s.resultRepo.ListByPlanID(ctx, planID, limit)
}

// SaveResult inserts a result and prunes old entries beyond maxResults.
func (s *ScheduledTestService) SaveResult(ctx context.Context, planID int64, maxResults int, result *ScheduledTestResult) error {
	result.PlanID = planID
	if _, err := s.resultRepo.Create(ctx, result); err != nil {
		return err
	}
	return s.resultRepo.PruneOldResults(ctx, planID, maxResults)
}

func nextPlanRun(plan *ScheduledTestPlan, now time.Time) (time.Time, error) {
	if plan == nil {
		return time.Time{}, fmt.Errorf("test plan is required")
	}
	cfg := plan.PelicanConfig
	if cfg == nil {
		return computeNextRun(plan.CronExpression, now)
	}
	cfg.PelicanQuestion = nil
	cfg.ActualPrompt = ""
	if err := validatePelicanPromptMode(cfg); err != nil {
		return time.Time{}, err
	}
	switch cfg.QuestionKind {
	case "", "pelican", "candy", "random_reasoning", "ciallo", OpenAICodexStateProbeQuestionKind:
	default:
		return time.Time{}, fmt.Errorf("invalid question kind")
	}
	if !isOpenAICodexStateProbePlan(cfg) && cfg.PromptMode != PelicanPromptModeRandom && strings.TrimSpace(cfg.Prompt) == "" {
		return time.Time{}, fmt.Errorf("pelican prompt is required")
	}
	if len(cfg.Prompt) > 32000 || strings.TrimSpace(plan.ModelID) == "" || len(plan.ModelID) > 100 {
		return time.Time{}, fmt.Errorf("pelican prompt and model are required (maximum 32000/100 bytes)")
	}
	if len(cfg.ModelIDs) > 50 {
		return time.Time{}, fmt.Errorf("select at most 50 quality models")
	}
	if len(cfg.ModelIDs) > 0 {
		models := make([]string, 0, len(cfg.ModelIDs))
		seen := make(map[string]bool, len(cfg.ModelIDs))
		for _, raw := range cfg.ModelIDs {
			model := strings.TrimSpace(raw)
			if model == "" || len(model) > 100 {
				return time.Time{}, fmt.Errorf("quality model must be 1–100 bytes")
			}
			if !seen[model] {
				models = append(models, model)
				seen[model] = true
			}
		}
		if isOpenAICodexStateProbePlan(cfg) && len(models) > 1 {
			return time.Time{}, fmt.Errorf("state probe supports only one model")
		}
		cfg.ModelIDs = models
		plan.ModelID = models[0]
	}
	if isOpenAICodexStateProbePlan(cfg) && cfg.ParallelCount != 1 {
		return time.Time{}, fmt.Errorf("state probe does not support parallel runs")
	}
	if cfg.ParallelCount < 1 || cfg.ParallelCount > 8 {
		return time.Time{}, fmt.Errorf("parallel count must be 1–8")
	}
	if normalizePelicanReasoningEffort(cfg.ReasoningEffort) == "" {
		return time.Time{}, fmt.Errorf("invalid reasoning effort")
	}
	if plan.MaxResults == 0 {
		plan.MaxResults = 100
	}
	if plan.MaxResults < 1 || plan.MaxResults > 200 {
		return time.Time{}, fmt.Errorf("pelican history retention must be 1–200 results")
	}
	if quality := cfg.Quality; quality != nil {
		if plan.AutoRecover {
			return time.Time{}, fmt.Errorf("quality plans use auto_restore, not connectivity auto_recover")
		}
		if quality.Action == QualityActionEnableBPS {
			if !isOpenAICodexStateProbePlan(cfg) {
				return time.Time{}, fmt.Errorf("the enable_bps action requires the state probe question")
			}
			if err := validateQualityBPSPolicy(quality.BPS); err != nil {
				return time.Time{}, err
			}
			quality.RemoveGroupIDs = nil
		} else {
			quality.BPS = nil
		}
	}
	cfg.ModelID = plan.ModelID
	return computeNextRun(plan.CronExpression, now)
}

func computeNextRun(cronExpr string, from time.Time) (time.Time, error) {
	sched, err := scheduledTestCronParser.Parse(cronExpr)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(from), nil
}
