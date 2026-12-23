package service

import "encoding/json"

const (
	QualityActionObserveOnly   = "observe_only"
	QualityActionRemoveModel   = "remove_models"
	QualityActionIsolateModels = "isolate_models"
)

type QualityPolicy struct {
	OAuth401MaxRounds    int               `json:"oauth_401_max_rounds,omitempty"`
	Admission            json.RawMessage   `json:"admission,omitempty"`
	TriggerOnUpstream5xx bool              `json:"trigger_on_upstream_5xx"`
	Judge                json.RawMessage   `json:"judge,omitempty"`
	ExpectedAnswer       string            `json:"expected_answer"`
	Action               string            `json:"action"`
	RemoveGroupIDs       []int64           `json:"remove_group_ids"`
	RemoveModels         []string          `json:"remove_models,omitempty"`
	RecoveryConcurrency  int               `json:"recovery_concurrency,omitempty"`
	RetestRestMinutes    int               `json:"retest_rest_minutes,omitempty"`
	AutoRestore          bool              `json:"auto_restore"`
	BPS                  *QualityBPSPolicy `json:"bps,omitempty"`
}

func (q *QualityPolicy) UsesModelResults() bool {
	return q.Action == QualityActionRemoveModel || q.Action == QualityActionIsolateModels
}

func (q *QualityPolicy) UsesRetestRest() bool {
	return q.Action == "remove_groups" || q.Action == "disable_scheduling" || q.UsesModelResults()
}
