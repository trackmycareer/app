DROP INDEX IF EXISTS idx_wins_job;

ALTER TABLE wins
    DROP CONSTRAINT IF EXISTS wins_saving_complete,
    DROP CONSTRAINT IF EXISTS wins_saving_only_on_cost_saving,
    DROP COLUMN IF EXISTS saving_period,
    DROP COLUMN IF EXISTS saving_currency,
    DROP COLUMN IF EXISTS saving_minor,
    DROP COLUMN IF EXISTS job_id;
