package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type openAISIWCRepository struct {
	db *sql.DB
}

func NewOpenAISIWCRepository(db *sql.DB) service.OpenAISIWCRepository {
	return &openAISIWCRepository{db: db}
}

func (r *openAISIWCRepository) SIWCRegistration(ctx context.Context, id int64, host string) (string, string, error) {
	var saved, ciphertext string
	err := r.db.QueryRowContext(ctx, `INSERT INTO openai_siwc_credentials(account_id,host_id) VALUES($1,$2)
 ON CONFLICT(account_id) DO UPDATE SET account_id=EXCLUDED.account_id RETURNING host_id,credentials_ciphertext`, id, host).Scan(&saved, &ciphertext)
	return saved, ciphertext, err
}

func (r *openAISIWCRepository) GetSIWCCredentials(ctx context.Context, id int64) (string, error) {
	var ciphertext string
	err := r.db.QueryRowContext(ctx, `SELECT credentials_ciphertext FROM openai_siwc_credentials WHERE account_id=$1`, id).Scan(&ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return ciphertext, err
}

func (r *openAISIWCRepository) SaveSIWCCredentials(ctx context.Context, id int64, credentials map[string]any, expected, replacement string, exactCredentials bool) (bool, error) {
	raw, err := json.Marshal(credentials)
	if err != nil {
		return false, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var locked int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE id=$1 AND deleted_at IS NULL AND platform='openai' AND type='oauth' AND parent_account_id IS NULL
 AND (($3 AND credentials=$2::jsonb) OR (NOT $3
 AND credentials->>'chatgpt_account_id' IS NOT DISTINCT FROM ($2::jsonb)->>'chatgpt_account_id'
 AND credentials->>'chatgpt_user_id' IS NOT DISTINCT FROM ($2::jsonb)->>'chatgpt_user_id'
 AND credentials->>'email' IS NOT DISTINCT FROM ($2::jsonb)->>'email'))
 FOR UPDATE`, id, string(raw), exactCredentials).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE openai_siwc_credentials SET credentials_ciphertext=$3,updated_at=NOW() WHERE account_id=$1 AND credentials_ciphertext=$2`, id, expected, replacement)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return false, err
	}
	return true, tx.Commit()
}
