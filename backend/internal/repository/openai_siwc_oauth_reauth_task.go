package repository

import (
	"context"
	"database/sql"
	"errors"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// CreateSIWCTask stores a SIWC-profile task in the common re-auth queue. The
// common worker creates the SIWC authorization session when it claims this
// task, so no session ID exists at insertion time.
func (r *openAIOAuthReauthRepository) CreateSIWCTask(ctx context.Context, accountID int64, expectedCredentialsHash string) (*service.OpenAIOAuthReauthTaskRecord, error) {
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
		VALUES ($1,$2,$3,$4,'siwc')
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
