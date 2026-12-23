package repository

import (
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type qualityGroup struct {
	AccountID     int64           `json:"account_id"`
	GroupID       int64           `json:"group_id"`
	Priority      int             `json:"priority"`
	CreatedAt     time.Time       `json:"created_at"`
	AllowedModels json.RawMessage `json:"allowed_models"`
}

type qualityState struct {
	RetestAfter         *time.Time                        `json:"retest_after,omitempty"`
	RestoreDiagnostic   *service.QualityRestoreDiagnostic `json:"-"`
	PersistentModels    bool                              `json:"persistent_models,omitempty"`
	Models              *qualityState                     `json:"models,omitempty"`
	Groups              *qualityState                     `json:"groups,omitempty"`
	IsolationModels     []string                          `json:"isolation_models,omitempty"`
	IsolationGroupIDs   []int64                           `json:"isolation_group_ids,omitempty"`
	Quality5xxEpisode   int64                             `json:"quality_5xx_episode,omitempty"`
	Action              string                            `json:"action"`
	AccountVersion      time.Time                         `json:"account_version"`
	Removed             []qualityGroup                    `json:"removed"`
	Remaining           json.RawMessage                   `json:"remaining"`
	FailureStreak       int                               `json:"failure_streak,omitempty"`
	PassStreak          int                               `json:"pass_streak,omitempty"`
	BPSPrevious         map[string]json.RawMessage        `json:"bps_previous,omitempty"`
	BPSApplied          map[string]json.RawMessage        `json:"bps_applied,omitempty"`
	ModelRateLimits     map[string]json.RawMessage        `json:"model_rate_limits,omitempty"`
	ModelApplied        map[string]json.RawMessage        `json:"model_applied,omitempty"`
	PreviousConcurrency *int                              `json:"previous_concurrency,omitempty"`
	AppliedConcurrency  *int                              `json:"applied_concurrency,omitempty"`
	RecoveryConcurrency int                               `json:"recovery_concurrency,omitempty"`
	RecoveryTarget      *int                              `json:"recovery_target,omitempty"`
	NativeRecovery      bool                              `json:"native_recovery,omitempty"`
}
