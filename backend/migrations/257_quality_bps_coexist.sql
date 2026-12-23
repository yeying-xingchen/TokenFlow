-- BPS settings and group/scheduling quarantine have independent ownership.
-- Keep one rule per scope, including paused rules, rather than one per account.
ALTER TABLE scheduled_test_plans ADD COLUMN IF NOT EXISTS pelican_config JSONB;
ALTER TABLE scheduled_test_results ADD COLUMN IF NOT EXISTS pelican_config JSONB;
DROP INDEX IF EXISTS scheduled_test_quality_account_unique;
CREATE UNIQUE INDEX IF NOT EXISTS scheduled_test_quality_account_scope_unique
 ON scheduled_test_plans (account_id,
   (CASE WHEN pelican_config->'quality'->>'action' = 'enable_bps' THEN 'bps' ELSE 'quarantine' END))
 WHERE pelican_config->'quality' IS NOT NULL;

CREATE TABLE IF NOT EXISTS account_quality_states (
    plan_id BIGINT PRIMARY KEY REFERENCES scheduled_test_plans(id) ON DELETE CASCADE,
    state JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
