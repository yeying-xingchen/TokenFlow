package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type openAISIWCReauthRepository struct{ db *sql.DB }

func NewOpenAISIWCReauthRepository(db *sql.DB) service.OpenAISIWCReauthTaskRepository {
	return &openAISIWCReauthRepository{db: db}
}

const siwcTaskColumns = `id,account_id,status,stage,COALESCE(worker_id,''),COALESCE(auth_session_id,''),expected_credentials_hash,COALESCE(error_message,''),attempt,created_at,updated_at,finished_at,oauth_profile`

// siwcTaskColumnsQualified is the same column list qualified with the tasks
// alias. ClaimNextSIWCTask updates from a CTE that also exposes an id column,
// so an unqualified RETURNING list is ambiguous in PostgreSQL.
const siwcTaskColumnsQualified = `tasks.id,tasks.account_id,tasks.status,tasks.stage,COALESCE(tasks.worker_id,''),COALESCE(tasks.auth_session_id,''),tasks.expected_credentials_hash,COALESCE(tasks.error_message,''),tasks.attempt,tasks.created_at,tasks.updated_at,tasks.finished_at,tasks.oauth_profile`

func scanSIWCTask(row *sql.Row) (*service.OpenAISIWCReauthTaskRecord, error) {
	var record service.OpenAISIWCReauthTaskRecord
	err := row.Scan(&record.ID, &record.AccountID, &record.Status, &record.Stage, &record.WorkerID, &record.AuthSessionID,
		&record.ExpectedCredentialsHash, &record.Error, &record.Attempt, &record.CreatedAt, &record.UpdatedAt, &record.FinishedAt, &record.OAuthProfile)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &record, err
}

func (r *openAISIWCReauthRepository) CreateSIWCTask(ctx context.Context, accountID int64, expectedHash, sessionID string) (*service.OpenAISIWCReauthTaskRecord, error) {
	row := r.db.QueryRowContext(ctx, `INSERT INTO openai_oauth_reauth_tasks(account_id,status,stage,expected_credentials_hash,auth_session_id,oauth_profile)
 VALUES($1,'queued','queued',$2,$3,'siwc') RETURNING `+siwcTaskColumns, accountID, expectedHash, sessionID)
	record, err := scanSIWCTask(row)
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		return nil, infraerrors.Conflict("OPENAI_REAUTH_TASK_ALREADY_ACTIVE", "an authorization task is already active")
	}
	return record, err
}

func (r *openAISIWCReauthRepository) GetLatestSIWCTask(ctx context.Context, accountID int64) (*service.OpenAISIWCReauthTaskRecord, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+siwcTaskColumns+` FROM openai_oauth_reauth_tasks WHERE account_id=$1 AND oauth_profile='siwc' ORDER BY created_at DESC,id DESC LIMIT 1`, accountID)
	return scanSIWCTask(row)
}

func (r *openAISIWCReauthRepository) GetSIWCTask(ctx context.Context, taskID int64) (*service.OpenAISIWCReauthTaskRecord, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+siwcTaskColumns+` FROM openai_oauth_reauth_tasks WHERE id=$1 AND oauth_profile='siwc'`, taskID)
	return scanSIWCTask(row)
}

func (r *openAISIWCReauthRepository) ClaimNextSIWCTask(ctx context.Context, workerID string, staleAfter time.Duration) (*service.OpenAISIWCReauthTaskRecord, error) {
	if staleAfter <= 0 {
		staleAfter = 30 * time.Minute
	}
	seconds := int64(staleAfter.Seconds())
	row := r.db.QueryRowContext(ctx, `WITH next_task AS (
 SELECT id FROM openai_oauth_reauth_tasks WHERE oauth_profile='siwc' AND (status='queued' OR (status='running' AND claimed_at<NOW()-($1*INTERVAL '1 second')))
 ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE openai_oauth_reauth_tasks AS tasks SET status='running',stage='starting',worker_id=$2,error_message=NULL,attempt=tasks.attempt+1,claimed_at=NOW(),finished_at=NULL,updated_at=NOW()
 FROM next_task WHERE tasks.id=next_task.id RETURNING `+siwcTaskColumnsQualified, seconds, workerID)
	record, err := scanSIWCTask(row)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, nil
	}
	return record, nil
}

func (r *openAISIWCReauthRepository) BeginSIWCCallback(ctx context.Context, taskID int64, workerID string) (*service.OpenAISIWCReauthTaskRecord, bool, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE openai_oauth_reauth_tasks SET status='callback_processing',stage='exchanging_token',updated_at=NOW() WHERE id=$1 AND worker_id=$2 AND oauth_profile='siwc' AND status='running'`, taskID, workerID)
	if err != nil {
		return nil, false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	record, err := r.GetSIWCTask(ctx, taskID)
	return record, n == 1, err
}

func (r *openAISIWCReauthRepository) UpdateSIWCStage(ctx context.Context, taskID int64, workerID, stage string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE openai_oauth_reauth_tasks SET stage=$3,updated_at=NOW() WHERE id=$1 AND worker_id=$2 AND oauth_profile='siwc' AND status IN ('running','callback_processing')`, taskID, workerID, stage)
	return err
}

func (r *openAISIWCReauthRepository) MarkSIWCSucceeded(ctx context.Context, taskID int64, workerID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE openai_oauth_reauth_tasks SET status='succeeded',stage='succeeded',error_message=NULL,finished_at=NOW(),updated_at=NOW() WHERE id=$1 AND worker_id=$2 AND oauth_profile='siwc'`, taskID, workerID)
	return err
}

func (r *openAISIWCReauthRepository) MarkSIWCFailed(ctx context.Context, taskID int64, workerID, reason string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE openai_oauth_reauth_tasks SET status='failed',stage='failed',error_message=$3,finished_at=NOW(),updated_at=NOW() WHERE id=$1 AND worker_id=$2 AND oauth_profile='siwc'`, taskID, workerID, reason)
	return err
}
