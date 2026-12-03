-- Per user working time, used to turn day, hour and week pay rates into yearly
-- figures on the compensation chart. A user with no row gets the UK full time
-- defaults (260 days, 1950 hours, 52 weeks) from the application, so a row is
-- only written once the user saves their own values.
--
-- Hours may carry one decimal place (for example 1462.5), so they are stored
-- as an exact integer count of tenths of an hour rather than a float.
CREATE TABLE working_time (
    user_id               UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    days_per_year         SMALLINT NOT NULL CHECK (days_per_year BETWEEN 1 AND 366),
    hours_per_year_tenths INTEGER  NOT NULL CHECK (hours_per_year_tenths BETWEEN 10 AND 87840),
    weeks_per_year        SMALLINT NOT NULL CHECK (weeks_per_year BETWEEN 1 AND 53),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
