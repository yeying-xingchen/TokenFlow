package service

import (
	"context"
	"strings"
	"time"
)

// Task center task types. Keep these values stable: the admin UI and the
// repository query use them as the task_type discriminator.
const (
	TaskCenterTypeUsageCleanup  = "usage_cleanup"
	TaskCenterTypeOpenAIReauth  = "openai_reauth"
	TaskCenterTypeSessionExport = "session_export"
	TaskCenterTypeBatchImage    = "batch_image"
	TaskCenterTypeScheduledTest = "scheduled_test"
	TaskCenterTypePromptAudit   = "prompt_audit"
)

// TaskCenterTaskTypes lists every supported task type in display order.
var TaskCenterTaskTypes = []string{
	TaskCenterTypeUsageCleanup,
	TaskCenterTypeOpenAIReauth,
	TaskCenterTypeSessionExport,
	TaskCenterTypeBatchImage,
	TaskCenterTypeScheduledTest,
	TaskCenterTypePromptAudit,
}

// TaskCenterFilter narrows the task list.
type TaskCenterFilter struct {
	Types    []string
	Status   string
	Query    string
	Page     int
	PageSize int
}

// TaskCenterTask is one durable task row, normalized across task sources.
type TaskCenterTask struct {
	Type       string     `json:"type"`
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Status     string     `json:"status"`
	Stage      string     `json:"stage,omitempty"`
	Summary    string     `json:"summary,omitempty"`
	Error      string     `json:"error,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// TaskCenterLog is one step or event belonging to a task.
type TaskCenterLog struct {
	Time    *time.Time `json:"time,omitempty"`
	Level   string     `json:"level"`
	Message string     `json:"message"`
}

// TaskCenterDetail is a task plus its log timeline.
type TaskCenterDetail struct {
	Task *TaskCenterTask `json:"task"`
	Logs []TaskCenterLog `json:"logs"`
}

// TaskCenterRepository reads tasks and their logs from the existing durable
// task tables. It is intentionally read-only.
type TaskCenterRepository interface {
	ListTasks(ctx context.Context, filter TaskCenterFilter) ([]TaskCenterTask, int64, error)
	GetTask(ctx context.Context, taskType, taskID string) (*TaskCenterTask, error)
	ListLogs(ctx context.Context, task *TaskCenterTask) ([]TaskCenterLog, error)
}

// TaskCenterService serves the admin task center.
type TaskCenterService struct {
	repo TaskCenterRepository
}

// NewTaskCenterService creates a TaskCenterService.
func NewTaskCenterService(repo TaskCenterRepository) *TaskCenterService {
	return &TaskCenterService{repo: repo}
}

// IsTaskCenterType reports whether taskType is a supported discriminator.
func IsTaskCenterType(taskType string) bool {
	switch strings.TrimSpace(taskType) {
	case TaskCenterTypeUsageCleanup,
		TaskCenterTypeOpenAIReauth,
		TaskCenterTypeSessionExport,
		TaskCenterTypeBatchImage,
		TaskCenterTypeScheduledTest,
		TaskCenterTypePromptAudit:
		return true
	default:
		return false
	}
}

// NormalizeTaskCenterTypes trims, deduplicates and validates a type filter.
func NormalizeTaskCenterTypes(types []string) ([]string, bool) {
	out := make([]string, 0, len(types))
	seen := make(map[string]struct{}, len(types))
	for _, raw := range types {
		taskType := strings.TrimSpace(raw)
		if taskType == "" {
			continue
		}
		if !IsTaskCenterType(taskType) {
			return nil, false
		}
		if _, ok := seen[taskType]; ok {
			continue
		}
		seen[taskType] = struct{}{}
		out = append(out, taskType)
	}
	return out, true
}

// List returns a page of tasks.
func (s *TaskCenterService) List(ctx context.Context, filter TaskCenterFilter) ([]TaskCenterTask, int64, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	if filter.PageSize > 200 {
		filter.PageSize = 200
	}
	filter.Status = strings.TrimSpace(filter.Status)
	filter.Query = strings.TrimSpace(filter.Query)
	return s.repo.ListTasks(ctx, filter)
}

// Detail returns one task with its log timeline.
func (s *TaskCenterService) Detail(ctx context.Context, taskType, taskID string) (*TaskCenterDetail, error) {
	task, err := s.repo.GetTask(ctx, taskType, taskID)
	if err != nil {
		return nil, err
	}
	logs, err := s.repo.ListLogs(ctx, task)
	if err != nil {
		return nil, err
	}
	if logs == nil {
		logs = []TaskCenterLog{}
	}
	return &TaskCenterDetail{Task: task, Logs: logs}, nil
}
