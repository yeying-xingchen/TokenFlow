ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS codex_ticket_enabled BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.codex_ticket_enabled IS
    'Admin-only Codex ticket preference for OpenAI groups. Does not initiate upstream requests.';
