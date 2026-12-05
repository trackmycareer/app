ALTER TABLE reminder_preferences DROP COLUMN IF EXISTS review_lead_weeks;
DROP INDEX IF EXISTS idx_jobs_review_due;
ALTER TABLE jobs
    DROP CONSTRAINT IF EXISTS jobs_review_months_when_on,
    DROP CONSTRAINT IF EXISTS jobs_review_months_valid,
    DROP COLUMN IF EXISTS review_discovery_dismissed_at,
    DROP COLUMN IF EXISTS review_next_date,
    DROP COLUMN IF EXISTS review_months,
    DROP COLUMN IF EXISTS review_reminders;
