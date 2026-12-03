-- Links a win to the role it happened in and records a monetary saving on
-- cost saving wins. Deleting a role must never delete wins, so the link is set
-- to NULL instead. The application also checks that the role belongs to the
-- same user, which the foreign key alone cannot express.
--
-- Savings are integer minor units (for example pennies) so they are exact. The
-- saving columns are only meaningful on cost_saving wins, and currency and
-- period are present exactly when an amount is.
ALTER TABLE wins
    ADD COLUMN job_id          UUID REFERENCES jobs(id) ON DELETE SET NULL,
    ADD COLUMN saving_minor    BIGINT CHECK (saving_minor > 0),
    ADD COLUMN saving_currency VARCHAR(3),
    ADD COLUMN saving_period   VARCHAR(20) CHECK (saving_period IN ('one_off', 'annual')),
    ADD CONSTRAINT wins_saving_only_on_cost_saving
        CHECK (saving_minor IS NULL OR category = 'cost_saving'),
    ADD CONSTRAINT wins_saving_complete
        CHECK (
            (saving_minor IS NULL AND saving_currency IS NULL AND saving_period IS NULL)
            OR (saving_minor IS NOT NULL AND saving_currency IS NOT NULL AND saving_period IS NOT NULL)
        );

CREATE INDEX idx_wins_job ON wins(user_id, job_id);
