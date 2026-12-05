-- Performance review cycle per role: a set of months plus an optional exact
-- next date that overrides the month for the next occurrence only.
ALTER TABLE jobs
    ADD COLUMN review_reminders              BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN review_months                 SMALLINT[] NOT NULL DEFAULT '{}',
    ADD COLUMN review_next_date              DATE,
    ADD COLUMN review_discovery_dismissed_at TIMESTAMPTZ,
    ADD CONSTRAINT jobs_review_months_valid
        CHECK (review_months <@ ARRAY[1,2,3,4,5,6,7,8,9,10,11,12]::SMALLINT[]),
    ADD CONSTRAINT jobs_review_months_when_on
        CHECK (NOT review_reminders OR cardinality(review_months) > 0);

-- Supports the daily review sweep (current roles with reminders on).
CREATE INDEX idx_jobs_review_due ON jobs(user_id)
    WHERE review_reminders AND end_date IS NULL;

-- One global lead time for review reminders, alongside the renewal settings.
ALTER TABLE reminder_preferences
    ADD COLUMN review_lead_weeks SMALLINT NOT NULL DEFAULT 4
        CHECK (review_lead_weeks IN (2, 4, 6));
