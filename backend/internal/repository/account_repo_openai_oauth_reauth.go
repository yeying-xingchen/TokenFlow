package repository

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.OpenAIOAuthReauthCredentialUpdater = (*accountRepository)(nil)

func (r *accountRepository) ApplyOpenAIOAuthReauth(ctx context.Context, taskID int64, workerID string, accountID int64, expectedCredentials, credentials, extra map[string]any) (bool, error) {
	expectedJSON, err := json.Marshal(expectedCredentials)
	if err != nil {
		return false, err
	}
	credentialsJSON, err := json.Marshal(credentials)
	if err != nil {
		return false, err
	}
	extraJSON, err := json.Marshal(extra)
	if err != nil {
		return false, err
	}
	var expiresAt *time.Time
	if raw, ok := credentials["subscription_expires_at"].(string); ok {
		if parsed, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(raw)); parseErr == nil {
			expiresAt = &parsed
		}
	}
	eventType := service.SchedulerOutboxEventAccountChanged
	dedupKey := schedulerOutboxDedupKey(eventType, &accountID, nil, nil)
	result, err := r.sql.ExecContext(ctx, `
		WITH locked_task AS (
			SELECT task.id, task.account_id FROM openai_oauth_reauth_tasks AS task
			WHERE task.id = $9 AND task.account_id = $1 AND task.worker_id = $10 AND task.status = $11
			FOR UPDATE
		), updated_account AS (
			UPDATE accounts AS a
			SET credentials = $3::jsonb,
				extra = COALESCE(a.extra, '{}'::jsonb) || COALESCE($4::jsonb, '{}'::jsonb),
				expires_at = COALESCE($14::timestamptz, a.expires_at),
				status = $5,
				error_message = NULL,
				rate_limited_at = NULL,
				rate_limit_reset_at = NULL,
				overload_until = NULL,
				temp_unschedulable_until = NULL,
				temp_unschedulable_reason = NULL,
				updated_at = NOW()
			FROM locked_task AS task
			WHERE a.id = task.account_id AND a.deleted_at IS NULL
				AND a.credentials = $2::jsonb AND a.status IN ('active', 'error')
			RETURNING a.id
		), completed_task AS (
			UPDATE openai_oauth_reauth_tasks AS task
			SET status = $12, stage = $13, error_message = NULL,
				finished_at = NOW(), updated_at = NOW()
			FROM updated_account AS account
			WHERE task.id = $9 AND task.account_id = account.id
			RETURNING task.account_id
		)
		INSERT INTO scheduler_outbox (event_type, account_id, group_id, payload, dedup_key)
		SELECT $6, account_id, NULL, $7, $8 FROM completed_task
		ON CONFLICT (dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING
	`, accountID, string(expectedJSON), string(credentialsJSON), string(extraJSON), service.StatusActive,
		eventType, nil, dedupKey, taskID, workerID,
		service.OpenAIOAuthReauthStatusCallbackProcessing, service.OpenAIOAuthReauthStatusSucceeded,
		service.OpenAIOAuthReauthStageSucceeded, expiresAt)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return false, err
	}
	r.syncSchedulerAccountSnapshot(ctx, accountID)
	return true, nil
}
