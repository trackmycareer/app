-- Marks which streak rules produced a row. Existing rows get 1 (old rules:
-- UTC days, any activity, no freeze) and are recomputed by the application;
-- rows created from now on default to 2.
ALTER TABLE user_streaks ADD COLUMN rules_version SMALLINT NOT NULL DEFAULT 1;
ALTER TABLE user_streaks ALTER COLUMN rules_version SET DEFAULT 2;
