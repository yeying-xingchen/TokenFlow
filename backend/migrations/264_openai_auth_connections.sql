-- Connection credentials use the existing durable credential encryptor in the
-- service. No plaintext token is copied by SQL; legacy slots remain authoritative
-- until explicitly moved to a managed connection.
CREATE TABLE IF NOT EXISTS openai_auth_connections (
    id UUID PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('codex','bps','siwc','api_key')),
    label TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','active','disabled','unlinked')),
    issuer TEXT NOT NULL DEFAULT '',
    client_id TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL DEFAULT '',
    identity_verified BOOLEAN NOT NULL DEFAULT FALSE,
    workspace TEXT NOT NULL DEFAULT '',
    resource TEXT NOT NULL DEFAULT '',
    audience TEXT NOT NULL DEFAULT '',
    scopes JSONB NOT NULL DEFAULT '[]',
    capabilities JSONB NOT NULL DEFAULT '[]',
    host_id TEXT NOT NULL DEFAULT '',
    credentials_ciphertext TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    preferred BOOLEAN NOT NULL DEFAULT FALSE,
    cooldown_until TIMESTAMPTZ,
    lease_owner TEXT NOT NULL DEFAULT '',
    lease_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (jsonb_typeof(scopes) = 'array' AND jsonb_typeof(capabilities) = 'array')
);
CREATE INDEX IF NOT EXISTS openai_auth_connections_account ON openai_auth_connections(account_id);
CREATE UNIQUE INDEX IF NOT EXISTS openai_auth_connections_preferred ON openai_auth_connections(account_id) WHERE preferred;

UPDATE openai_auth_connections
SET capabilities=capabilities-'chat_completions',revision=revision+1,updated_at=NOW()
WHERE kind='bps' AND capabilities ? 'chat_completions';

ALTER TABLE openai_auth_connections ADD COLUMN IF NOT EXISTS refresh_state TEXT NOT NULL DEFAULT 'idle';
ALTER TABLE openai_auth_connections ADD COLUMN IF NOT EXISTS refresh_attempt_id TEXT NOT NULL DEFAULT '';
ALTER TABLE openai_auth_connections ADD COLUMN IF NOT EXISTS refresh_candidate_ciphertext TEXT NOT NULL DEFAULT '';
ALTER TABLE openai_auth_connections ADD COLUMN IF NOT EXISTS lease_epoch BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS openai_auth_connection_policies (
    account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS openai_excel_oauth_credentials (
    account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    credentials_ciphertext TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS openai_auth_connection_usage (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    connection_id UUID NOT NULL REFERENCES openai_auth_connections(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(account_id, api_key_id, request_id)
);
CREATE INDEX IF NOT EXISTS openai_auth_connection_usage_lookup
    ON openai_auth_connection_usage(account_id, api_key_id, created_at DESC);

CREATE TABLE IF NOT EXISTS openai_auth_connection_affinity (
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    session_hash TEXT NOT NULL,
    connection_id UUID NOT NULL REFERENCES openai_auth_connections(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(account_id, api_key_id, session_hash)
);
CREATE INDEX IF NOT EXISTS openai_auth_connection_affinity_expiry
    ON openai_auth_connection_affinity(expires_at);
