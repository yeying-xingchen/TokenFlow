package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type openAIReloginCredentialRepository struct {
	db *sql.DB
}

func NewOpenAIReloginCredentialRepository(db *sql.DB) service.OpenAIReloginCredentialRepository {
	return &openAIReloginCredentialRepository{db: db}
}

func (r *openAIReloginCredentialRepository) UpsertCredentialConfig(ctx context.Context, config *service.OpenAIReloginStoredCredentials) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO openai_oauth_reauth_configs(
 account_id,login_email,credential_mode,engine,proxy_source,password_ciphertext,totp_secret_ciphertext
 ) VALUES($1,$2,'password_totp','local_worker','account',$3,$4)
 ON CONFLICT(account_id) DO UPDATE SET login_email=EXCLUDED.login_email,credential_mode='password_totp',
 password_ciphertext=EXCLUDED.password_ciphertext,totp_secret_ciphertext=EXCLUDED.totp_secret_ciphertext,updated_at=NOW()`,
		config.AccountID, config.LoginEmail, config.PasswordCiphertext, config.TOTPSecretCiphertext)
	return err
}

func (r *openAIReloginCredentialRepository) GetCredentialConfig(ctx context.Context, accountID int64) (*service.OpenAIReloginStoredCredentials, error) {
	config := &service.OpenAIReloginStoredCredentials{}
	err := r.db.QueryRowContext(ctx, `SELECT account_id,login_email,COALESCE(password_ciphertext,''),COALESCE(totp_secret_ciphertext,'')
 FROM openai_oauth_reauth_configs WHERE account_id=$1`, accountID).Scan(&config.AccountID, &config.LoginEmail, &config.PasswordCiphertext, &config.TOTPSecretCiphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return config, err
}
