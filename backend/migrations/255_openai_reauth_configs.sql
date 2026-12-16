CREATE TABLE IF NOT EXISTS openai_oauth_reauth_configs (
 account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
 login_email TEXT NOT NULL,
 credential_mode TEXT NOT NULL DEFAULT 'password_totp',
 engine TEXT NOT NULL DEFAULT 'local_worker',
 proxy_source TEXT NOT NULL DEFAULT 'account',
 proxy_id BIGINT REFERENCES proxies(id) ON DELETE SET NULL,
 password_ciphertext TEXT,
 totp_secret_ciphertext TEXT,
 otp_url_ciphertext TEXT,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
