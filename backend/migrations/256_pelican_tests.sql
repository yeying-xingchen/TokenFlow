ALTER TABLE scheduled_test_plans ADD COLUMN IF NOT EXISTS pelican_config JSONB;
ALTER TABLE scheduled_test_plans ADD COLUMN IF NOT EXISTS running_until TIMESTAMPTZ;
ALTER TABLE scheduled_test_results ADD COLUMN IF NOT EXISTS pelican_config JSONB;

CREATE TABLE IF NOT EXISTS pelican_showcase_items (
    id               BIGSERIAL PRIMARY KEY,
    group_id         BIGINT      NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    source_result_id BIGINT      NOT NULL,
    model_id         TEXT        NOT NULL DEFAULT '',
    reasoning_effort TEXT        NOT NULL DEFAULT '',
    response_text    TEXT        NOT NULL,
    latency_ms       BIGINT      NOT NULL DEFAULT 0,
    generated_at     TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (group_id, source_result_id)
);
CREATE INDEX IF NOT EXISTS idx_pelican_showcase_items_group_generated
    ON pelican_showcase_items (group_id, generated_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS pelican_group_test_plans (
    id              BIGSERIAL    PRIMARY KEY,
    group_id        BIGINT       NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    model_id        VARCHAR(100) NOT NULL DEFAULT '',
    cron_expression VARCHAR(100) NOT NULL DEFAULT '*/30 * * * *',
    enabled         BOOLEAN      NOT NULL DEFAULT false,
    pelican_config  JSONB        NOT NULL,
    last_run_at     TIMESTAMPTZ,
    next_run_at     TIMESTAMPTZ,
    running_until   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pelican_group_test_plans_group
    ON pelican_group_test_plans (group_id);
CREATE INDEX IF NOT EXISTS idx_pelican_group_test_plans_due
    ON pelican_group_test_plans (next_run_at) WHERE enabled = true;

CREATE TABLE IF NOT EXISTS pelican_group_test_results (
    id             BIGINT      PRIMARY KEY DEFAULT nextval('scheduled_test_results_id_seq'),
    plan_id        BIGINT      NOT NULL REFERENCES pelican_group_test_plans(id) ON DELETE CASCADE,
    account_id     BIGINT,
    account_name   TEXT        NOT NULL DEFAULT '',
    attempts       JSONB       NOT NULL DEFAULT '[]'::jsonb,
    status         VARCHAR(20) NOT NULL,
    response_text  TEXT        NOT NULL DEFAULT '',
    error_message  TEXT        NOT NULL DEFAULT '',
    latency_ms     BIGINT      NOT NULL DEFAULT 0,
    pelican_config JSONB,
    started_at     TIMESTAMPTZ NOT NULL,
    finished_at    TIMESTAMPTZ NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    cost_usd       NUMERIC(20, 10),
    cost_incomplete BOOLEAN    NOT NULL DEFAULT FALSE
);
CREATE INDEX IF NOT EXISTS idx_pelican_group_test_results_plan
    ON pelican_group_test_results (plan_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_pelican_group_test_results_created
    ON pelican_group_test_results (created_at);

CREATE TABLE IF NOT EXISTS pelican_group_test_daily_costs (
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    cost_date DATE NOT NULL,
    cost_usd NUMERIC(20, 10) NOT NULL DEFAULT 0,
    unpriced_count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (group_id, cost_date)
);

CREATE TABLE IF NOT EXISTS pelican_question_banks (
    revision BIGINT PRIMARY KEY CHECK (revision > 0),
    published_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    questions JSONB NOT NULL CHECK (jsonb_typeof(questions) = 'array' AND jsonb_array_length(questions) BETWEEN 1 AND 100)
);

CREATE TABLE IF NOT EXISTS pelican_question_bank_rounds (
    due_at TIMESTAMPTZ PRIMARY KEY,
    revision BIGINT REFERENCES pelican_question_banks(revision)
);
