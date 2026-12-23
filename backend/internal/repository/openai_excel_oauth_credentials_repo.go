package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

var _ service.OpenAIExcelOAuthRepository = (*openAIOAuthReauthRepository)(nil)

func (r *openAIOAuthReauthRepository) CreateExcelTask(ctx context.Context, accountID int64, expectedCredentialsHash string) (*service.OpenAIOAuthReauthTaskRecord, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var monitoredID int64
	if err := tx.QueryRowContext(ctx, `SELECT account_id FROM account_token_guard_v2_accounts WHERE account_id=$1 FOR UPDATE`, accountID).Scan(&monitoredID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	row := tx.QueryRowContext(ctx, `
		INSERT INTO openai_oauth_reauth_tasks (account_id,status,stage,expected_credentials_hash,oauth_profile)
		VALUES ($1,$2,$3,$4,'excel')
		RETURNING id,account_id,status,stage,COALESCE(worker_id,''),COALESCE(auth_session_id,''),
			expected_credentials_hash,COALESCE(error_message,''),attempt,created_at,updated_at,finished_at,oauth_profile
	`, accountID, service.OpenAIOAuthReauthStatusQueued, service.OpenAIOAuthReauthStageQueued, expectedCredentialsHash)
	record, err := scanOpenAIOAuthReauthTask(row)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, infraerrors.Conflict("OPENAI_REAUTH_TASK_ALREADY_ACTIVE", "a re-login task is already active for this account")
		}
		return nil, err
	}
	return record, tx.Commit()
}

func (r *openAIOAuthReauthRepository) GetLatestExcelTask(ctx context.Context, accountID int64) (*service.OpenAIOAuthReauthTaskRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id,account_id,status,stage,COALESCE(worker_id,''),COALESCE(auth_session_id,''),
			expected_credentials_hash,COALESCE(error_message,''),attempt,created_at,updated_at,finished_at,oauth_profile
		FROM openai_oauth_reauth_tasks
		WHERE account_id=$1 AND oauth_profile='excel'
		ORDER BY created_at DESC,id DESC LIMIT 1
	`, accountID)
	record, err := scanOpenAIOAuthReauthTask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return record, err
}

func (r *openAIOAuthReauthRepository) PrepareMissingExcelRoutes(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO openai_excel_oauth_credentials(account_id,credentials_ciphertext)
		SELECT a.id,'' FROM accounts AS a
		WHERE a.deleted_at IS NULL AND a.parent_account_id IS NULL
			AND a.platform='openai' AND a.type='oauth'
			AND COALESCE(a.extra,'{}'::jsonb)->'openai_excel_bps'='true'::jsonb
			AND NOT EXISTS (SELECT 1 FROM openai_auth_connection_policies policy WHERE policy.account_id=a.id AND policy.enabled)
		ON CONFLICT(account_id) DO NOTHING
	`)
	return err
}

func (r *openAIOAuthReauthRepository) ListMissingExcelAuthorizations(ctx context.Context, limit int) ([]int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT a.id FROM accounts AS a
		JOIN openai_excel_oauth_credentials grant ON grant.account_id=a.id
		WHERE a.deleted_at IS NULL AND a.parent_account_id IS NULL
			AND a.platform='openai' AND a.type='oauth' AND a.status='active'
			AND COALESCE(a.extra,'{}'::jsonb)->'openai_excel_bps'='true'::jsonb
			AND grant.credentials_ciphertext=''
			AND NOT EXISTS (SELECT 1 FROM openai_oauth_reauth_tasks task
				WHERE task.account_id=a.id AND task.oauth_profile='excel'
					AND (task.status IN ('queued','running','callback_processing')
						OR task.created_at>NOW()-INTERVAL '15 minutes'))
		ORDER BY a.id LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *openAIOAuthReauthRepository) GetExcelCredentials(ctx context.Context, accountID int64) (string, error) {
	var ciphertext string
	err := r.db.QueryRowContext(ctx, `SELECT credentials_ciphertext FROM openai_excel_oauth_credentials WHERE account_id=$1`, accountID).Scan(&ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return ciphertext, err
}

func encodeExcelDiagnosis(states []service.ExcelBPSCredentialState) (any, error) {
	if len(states) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(states[len(states)-1])
	if err != nil {
		return nil, err
	}
	return string(raw), nil
}

func updateExcelDiagnosis(ctx context.Context, tx *sql.Tx, accountID int64, state any, clearPending bool) error {
	if state == nil {
		return nil
	}
	pendingSQL := ""
	if clearPending {
		pendingSQL = " - 'openai_excel_bps_authorization_pending'"
	}
	_, err := tx.ExecContext(ctx, `UPDATE accounts SET extra=jsonb_set(COALESCE(extra,'{}'::jsonb),'{openai_excel_bps_credential_state}',$2::jsonb,true)`+pendingSQL+`,updated_at=NOW() WHERE id=$1`, accountID, state)
	return err
}

func (r *openAIOAuthReauthRepository) ApplyExcelCredentials(ctx context.Context, record *service.OpenAIOAuthReauthTaskRecord, expectedPrimary map[string]any, ciphertext string, states ...service.ExcelBPSCredentialState) (bool, error) {
	if record == nil {
		return false, nil
	}
	expectedJSON, err := json.Marshal(expectedPrimary)
	if err != nil {
		return false, err
	}
	state, err := encodeExcelDiagnosis(states)
	if err != nil {
		return false, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var taskAccountID int64
	if err := tx.QueryRowContext(ctx, `SELECT account_id FROM openai_oauth_reauth_tasks WHERE id=$1 AND account_id=$2 AND worker_id=$3 AND status=$4 AND oauth_profile='excel' FOR UPDATE`, record.ID, record.AccountID, record.WorkerID, service.OpenAIOAuthReauthStatusCallbackProcessing).Scan(&taskAccountID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO openai_excel_oauth_credentials(account_id,credentials_ciphertext,updated_at)
		SELECT id,$2,NOW() FROM accounts
		WHERE id=$1 AND deleted_at IS NULL AND credentials=$3::jsonb
		ON CONFLICT(account_id) DO UPDATE SET credentials_ciphertext=EXCLUDED.credentials_ciphertext,updated_at=NOW()
		WHERE EXISTS(SELECT 1 FROM accounts WHERE id=$1 AND deleted_at IS NULL AND credentials=$3::jsonb)
	`, record.AccountID, ciphertext, string(expectedJSON))
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed == 0 {
		return false, err
	}
	if err := updateExcelDiagnosis(ctx, tx, record.AccountID, state, true); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE openai_oauth_reauth_tasks SET status=$2,stage=$3,error_message=NULL,finished_at=NOW(),updated_at=NOW() WHERE id=$1 AND worker_id=$4 AND status=$5`, record.ID, service.OpenAIOAuthReauthStatusSucceeded, service.OpenAIOAuthReauthStageSucceeded, record.WorkerID, service.OpenAIOAuthReauthStatusCallbackProcessing); err != nil {
		return false, err
	}
	if err := enqueueSchedulerOutbox(ctx, tx, service.SchedulerOutboxEventAccountChanged, &record.AccountID, nil, nil); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (r *openAIOAuthReauthRepository) ReplaceExcelCredentials(ctx context.Context, accountID int64, expected, replacement string, states ...service.ExcelBPSCredentialState) (bool, error) {
	state, err := encodeExcelDiagnosis(states)
	if err != nil {
		return false, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, accountID).Scan(&locked); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE openai_excel_oauth_credentials SET credentials_ciphertext=$3,updated_at=NOW() WHERE account_id=$1 AND credentials_ciphertext=$2`, accountID, expected, replacement)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed == 0 {
		return false, err
	}
	if err := updateExcelDiagnosis(ctx, tx, accountID, state, true); err != nil {
		return false, err
	}
	if err := enqueueSchedulerOutbox(ctx, tx, service.SchedulerOutboxEventAccountChanged, &accountID, nil, nil); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (r *openAIOAuthReauthRepository) DeleteExcelCredentials(ctx context.Context, accountID int64, expected string, states ...service.ExcelBPSCredentialState) error {
	if len(states) == 0 {
		states = []service.ExcelBPSCredentialState{service.ExcelBPSGrantFailure("token_revoked")}
	}
	state, err := encodeExcelDiagnosis(states)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, accountID).Scan(&locked); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM openai_excel_oauth_credentials WHERE account_id=$1 AND credentials_ciphertext=$2`, accountID, expected)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return tx.Rollback()
	}
	if err := updateExcelDiagnosis(ctx, tx, accountID, state, false); err != nil {
		return err
	}
	if err := enqueueSchedulerOutbox(ctx, tx, service.SchedulerOutboxEventAccountChanged, &accountID, nil, nil); err != nil {
		return err
	}
	return tx.Commit()
}
