-- Weekly prompt to log wins. One row per user, created lazily. Opt in, so a
-- missing row means off.
CREATE TABLE weekly_prompt_preferences (
    user_id             UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    enabled             BOOLEAN NOT NULL DEFAULT FALSE,
    -- ISO 8601 weekday, 1 = Monday. The API accepts 1 to 5.
    weekday             SMALLINT NOT NULL DEFAULT 5 CHECK (weekday BETWEEN 1 AND 7),
    slot                VARCHAR(10) NOT NULL DEFAULT 'afternoon'
        CHECK (slot IN ('morning', 'afternoon', 'evening')),
    enabled_at          TIMESTAMPTZ,
    paused_at           TIMESTAMPTZ,
    -- Consecutive prompts sent with no win logged afterwards. At 4 the next
    -- due prompt is replaced by the auto pause email.
    unanswered_count    SMALLINT NOT NULL DEFAULT 0 CHECK (unanswered_count >= 0),
    -- Local ISO Monday of the week the dashboard card was hidden ("Not this week").
    card_dismissed_week DATE,
    offer_dismissed_at  TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (paused_at IS NULL OR enabled)
);

CREATE INDEX idx_weekly_prompt_active ON weekly_prompt_preferences(user_id)
    WHERE enabled AND paused_at IS NULL;

-- Idempotency anchor and audit for the weekly sweep. At most one row per user
-- per local ISO week: the sweep claims the row (INSERT ... ON CONFLICT DO
-- NOTHING) before sending, so two ticks or two instances never send twice.
CREATE TABLE weekly_prompt_sends (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    week_start DATE NOT NULL,
    kind       VARCHAR(20) NOT NULL CHECK (kind IN ('prompt', 'pause_notice', 'skipped')),
    status     VARCHAR(10) NOT NULL CHECK (status IN ('claimed', 'sent', 'failed', 'skipped')),
    attempts   SMALLINT NOT NULL DEFAULT 1 CHECK (attempts BETWEEN 1 AND 5),
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at    TIMESTAMPTZ,
    UNIQUE (user_id, week_start)
);

-- Single purpose tokens for actions taken from an email without signing in
-- (unsubscribe, undo, resume). Only a SHA-256 hash is stored; a fresh token is
-- minted for every email sent, so old emails keep working until they expire.
CREATE TABLE email_action_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose      VARCHAR(30) NOT NULL CHECK (purpose IN ('weekly_prompt')),
    token_hash   BYTEA NOT NULL UNIQUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at   TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ,
    CHECK (expires_at > created_at)
);

CREATE INDEX idx_email_action_tokens_user ON email_action_tokens(user_id, purpose);
CREATE INDEX idx_email_action_tokens_expiry ON email_action_tokens(expires_at);

-- "Win logged since Monday" and the 8 week summary both scan by created_at.
CREATE INDEX idx_wins_user_created ON wins(user_id, created_at DESC);
