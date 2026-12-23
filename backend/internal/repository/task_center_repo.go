package repository

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// taskCenterUnionSQL normalizes the durable task tables into one read-only
// view. The admin task center only exposes metadata; task payloads and
// credentials are never selected here.
const taskCenterUnionSQL = `
SELECT
    'usage_cleanup'::text AS task_type,
    u.id::text AS task_id,
    ('#' || u.id)::text AS title,
    COALESCE(u.status, '')::text AS status,
    ''::text AS stage,
    ('created_by=' || u.created_by || ' deleted_rows=' || u.deleted_rows)::text AS summary,
    COALESCE(u.error_message, '')::text AS error_message,
    u.created_at,
    u.started_at,
    u.finished_at
FROM usage_cleanup_tasks u
UNION ALL
SELECT
    'openai_reauth'::text,
    t.id::text,
    ('account #' || t.account_id || ' · task #' || t.id)::text,
    COALESCE(t.status, '')::text,
    COALESCE(t.stage, '')::text,
    ('account_id=' || t.account_id || ' profile=' || COALESCE(t.oauth_profile, 'codex'))::text,
    COALESCE(t.error_message, '')::text,
    t.created_at,
    t.claimed_at,
    t.finished_at
FROM openai_oauth_reauth_tasks t
UNION ALL
SELECT
    'session_export'::text,
    e.id::text,
    ('account #' || e.account_id || ' · task #' || e.id)::text,
    COALESCE(e.status, '')::text,
    COALESCE(e.stage, '')::text,
    ('account_id=' || e.account_id)::text,
    COALESCE(e.error_code, '')::text,
    e.created_at,
    e.claimed_at,
    e.finished_at
FROM openai_session_export_tasks e
UNION ALL
SELECT
    'batch_image'::text,
    j.batch_id::text,
    COALESCE(NULLIF(j.task_name, ''), j.batch_id)::text,
    COALESCE(j.status, '')::text,
    ''::text,
    ('model=' || j.model || ' provider=' || j.provider || ' success=' || j.success_count || ' fail=' || j.fail_count || ' total=' || j.item_count)::text,
    COALESCE(j.last_error_message, '')::text,
    j.created_at,
    j.started_at,
    j.finished_at
FROM batch_image_jobs j
UNION ALL
SELECT
    'scheduled_test'::text,
    r.id::text,
    ('plan #' || r.plan_id || ' · result #' || r.id)::text,
    COALESCE(r.status, '')::text,
    ''::text,
    ('plan_id=' || r.plan_id || ' latency_ms=' || r.latency_ms)::text,
    COALESCE(r.error_message, '')::text,
    r.created_at,
    r.started_at,
    r.finished_at
FROM scheduled_test_results r
UNION ALL
SELECT
    'prompt_audit'::text,
    p.id::text,
    ('request #' || p.id)::text,
    COALESCE(p.status, '')::text,
    COALESCE(p.stage, '')::text,
    ('model=' || p.model || ' endpoint=' || p.endpoint)::text,
    COALESCE(p.last_error_message, '')::text,
    p.created_at,
    p.processing_started_at,
    p.processed_at
FROM prompt_audit_jobs p
`

type taskCenterRepository struct {
	db *sql.DB
}

// NewTaskCenterRepository creates the read-only task center repository.
func NewTaskCenterRepository(db *sql.DB) service.TaskCenterRepository {
	return &taskCenterRepository{db: db}
}

func taskCenterWhere(filter service.TaskCenterFilter) (string, []any) {
	clauses := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if len(filter.Types) > 0 {
		args = append(args, pq.Array(filter.Types))
		clauses = append(clauses, fmt.Sprintf("task_type = ANY($%d)", len(args)))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		clauses = append(clauses, fmt.Sprintf("lower(status) = lower($%d)", len(args)))
	}
	if filter.Query != "" {
		args = append(args, "%"+filter.Query+"%")
		clauses = append(clauses, fmt.Sprintf("(title ILIKE $%d OR summary ILIKE $%d OR error_message ILIKE $%d)", len(args), len(args), len(args)))
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func scanTaskCenterTask(row interface{ Scan(...any) error }) (*service.TaskCenterTask, error) {
	task := &service.TaskCenterTask{}
	var startedAt, finishedAt sql.NullTime
	if err := row.Scan(
		&task.Type, &task.ID, &task.Title, &task.Status, &task.Stage,
		&task.Summary, &task.Error, &task.CreatedAt, &startedAt, &finishedAt,
	); err != nil {
		return nil, err
	}
	if startedAt.Valid {
		value := startedAt.Time
		task.StartedAt = &value
	}
	if finishedAt.Valid {
		value := finishedAt.Time
		task.FinishedAt = &value
	}
	return task, nil
}

func (r *taskCenterRepository) ListTasks(ctx context.Context, filter service.TaskCenterFilter) ([]service.TaskCenterTask, int64, error) {
	where, args := taskCenterWhere(filter)
	countQuery := "WITH tasks AS (" + taskCenterUnionSQL + ") SELECT COUNT(*) FROM tasks" + where
	var total int64
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []service.TaskCenterTask{}, 0, nil
	}

	query := "WITH tasks AS (" + taskCenterUnionSQL + ") " +
		"SELECT task_type, task_id, title, status, stage, summary, error_message, created_at, started_at, finished_at FROM tasks" +
		where + " ORDER BY created_at DESC, task_type ASC, task_id DESC"
	pageArgs := append([]any{}, args...)
	pageArgs = append(pageArgs, filter.PageSize, (filter.Page-1)*filter.PageSize)
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(pageArgs)-1, len(pageArgs))

	rows, err := r.db.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.TaskCenterTask, 0, filter.PageSize)
	for rows.Next() {
		task, err := scanTaskCenterTask(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *task)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (r *taskCenterRepository) GetTask(ctx context.Context, taskType, taskID string) (*service.TaskCenterTask, error) {
	query := "WITH tasks AS (" + taskCenterUnionSQL + ") " +
		"SELECT task_type, task_id, title, status, stage, summary, error_message, created_at, started_at, finished_at " +
		"FROM tasks WHERE task_type = $1 AND task_id = $2 LIMIT 1"
	return scanTaskCenterTask(r.db.QueryRowContext(ctx, query, taskType, taskID))
}

func appendTimeLog(logs []service.TaskCenterLog, at time.Time, level, message string) []service.TaskCenterLog {
	value := at
	return append(logs, service.TaskCenterLog{Time: &value, Level: level, Message: message})
}

func appendOptionalTimeLog(logs []service.TaskCenterLog, at *time.Time, level, message string) []service.TaskCenterLog {
	if at == nil {
		return logs
	}
	return appendTimeLog(logs, *at, level, message)
}

func taskCenterLogTime(task *service.TaskCenterTask) *time.Time {
	if task.FinishedAt != nil {
		return task.FinishedAt
	}
	if task.StartedAt != nil {
		return task.StartedAt
	}
	value := task.CreatedAt
	return &value
}

func truncateTaskCenterText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	cut := limit
	for cut > 0 && (value[cut]&0xC0) == 0x80 {
		cut--
	}
	return value[:cut] + "…"
}

func sortTaskCenterLogs(logs []service.TaskCenterLog) {
	sort.SliceStable(logs, func(i, j int) bool {
		left, right := logs[i].Time, logs[j].Time
		if left == nil || right == nil {
			return left == nil && right != nil
		}
		return left.Before(*right)
	})
}

func (r *taskCenterRepository) ListLogs(ctx context.Context, task *service.TaskCenterTask) ([]service.TaskCenterLog, error) {
	if task == nil {
		return []service.TaskCenterLog{}, nil
	}
	logs := make([]service.TaskCenterLog, 0, 8)
	logs = appendTimeLog(logs, task.CreatedAt, "info", "created")
	logs = appendOptionalTimeLog(logs, task.StartedAt, "info", "started")
	if task.Stage != "" {
		logs = appendOptionalTimeLog(logs, taskCenterLogTime(task), "info", "stage: "+task.Stage)
	}
	if task.Error != "" {
		level := "error"
		if strings.EqualFold(task.Status, "cancelled") || strings.EqualFold(task.Status, "expired") {
			level = "warn"
		}
		logs = appendTimeLog(logs, *taskCenterLogTime(task), level, "error: "+task.Error)
	}
	if task.FinishedAt != nil {
		level := "info"
		switch strings.ToLower(task.Status) {
		case "failed", "partial_success":
			level = "error"
		case "cancelled", "expired":
			level = "warn"
		}
		logs = appendTimeLog(logs, *task.FinishedAt, level, "finished: "+task.Status)
	}

	switch task.Type {
	case service.TaskCenterTypeUsageCleanup:
		r.appendUsageCleanupLogs(ctx, task, &logs)
	case service.TaskCenterTypeScheduledTest:
		r.appendScheduledTestLogs(ctx, task, &logs)
	case service.TaskCenterTypeBatchImage:
		r.appendBatchImageLogs(ctx, task, &logs)
	case service.TaskCenterTypePromptAudit:
		r.appendPromptAuditLogs(ctx, task, &logs)
	}
	sortTaskCenterLogs(logs)
	return logs, nil
}

func (r *taskCenterRepository) appendUsageCleanupLogs(ctx context.Context, task *service.TaskCenterTask, logs *[]service.TaskCenterLog) {
	id, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		return
	}
	var deletedRows int64
	var filters string
	err = r.db.QueryRowContext(ctx,
		`SELECT deleted_rows, COALESCE(filters::text, '') FROM usage_cleanup_tasks WHERE id = $1`,
		id,
	).Scan(&deletedRows, &filters)
	if err != nil {
		return
	}
	*logs = append(*logs, service.TaskCenterLog{
		Time:    taskCenterLogTime(task),
		Level:   "info",
		Message: fmt.Sprintf("deleted_rows=%d filters=%s", deletedRows, truncateTaskCenterText(filters, 500)),
	})
}

func (r *taskCenterRepository) appendScheduledTestLogs(ctx context.Context, task *service.TaskCenterTask, logs *[]service.TaskCenterLog) {
	id, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		return
	}
	var responseText string
	var latencyMs int64
	err = r.db.QueryRowContext(ctx,
		`SELECT COALESCE(response_text, ''), latency_ms FROM scheduled_test_results WHERE id = $1`,
		id,
	).Scan(&responseText, &latencyMs)
	if err != nil {
		return
	}
	if response := truncateTaskCenterText(responseText, 2000); response != "" {
		*logs = append(*logs, service.TaskCenterLog{
			Time:    taskCenterLogTime(task),
			Level:   "info",
			Message: "response: " + response,
		})
	}
	*logs = append(*logs, service.TaskCenterLog{
		Time:    taskCenterLogTime(task),
		Level:   "info",
		Message: fmt.Sprintf("latency_ms=%d", latencyMs),
	})
}

func (r *taskCenterRepository) appendBatchImageLogs(ctx context.Context, task *service.TaskCenterTask, logs *[]service.TaskCenterLog) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT created_at, event_type, COALESCE(payload::text, '')
		 FROM batch_image_events WHERE job_id = $1
		 ORDER BY created_at ASC, id ASC LIMIT 500`,
		task.ID,
	)
	if err != nil {
		return
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var at time.Time
		var eventType, payload string
		if err := rows.Scan(&at, &eventType, &payload); err != nil {
			continue
		}
		level := "info"
		lower := strings.ToLower(eventType)
		if strings.Contains(lower, "error") || strings.Contains(lower, "failed") {
			level = "error"
		}
		message := eventType
		if payload = truncateTaskCenterText(payload, 2000); payload != "" {
			message += " " + payload
		}
		*logs = append(*logs, service.TaskCenterLog{Time: &at, Level: level, Message: message})
	}
}

func (r *taskCenterRepository) appendPromptAuditLogs(ctx context.Context, task *service.TaskCenterTask, logs *[]service.TaskCenterLog) {
	id, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		return
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT created_at, decision, risk_level, action, COALESCE(categories::text, '[]'), COALESCE(matched_scanners::text, '[]')
		 FROM prompt_audit_events WHERE job_id = $1
		 ORDER BY created_at ASC, id ASC LIMIT 500`,
		id,
	)
	if err != nil {
		return
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var at time.Time
		var decision, riskLevel, action, categories, scanners string
		if err := rows.Scan(&at, &decision, &riskLevel, &action, &categories, &scanners); err != nil {
			continue
		}
		level := "info"
		switch strings.ToLower(riskLevel) {
		case "high":
			level = "warn"
		case "critical":
			level = "error"
		}
		message := fmt.Sprintf("decision=%s risk=%s action=%s", decision, riskLevel, action)
		if categories = truncateTaskCenterText(categories, 500); categories != "" && categories != "[]" {
			message += " categories=" + categories
		}
		if scanners = truncateTaskCenterText(scanners, 500); scanners != "" && scanners != "[]" {
			message += " scanners=" + scanners
		}
		*logs = append(*logs, service.TaskCenterLog{Time: &at, Level: level, Message: message})
	}
}
