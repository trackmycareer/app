-- Full text search across a user's records (global search).
--
-- Each searchable table gets a stored, generated tsvector and a GIN index.
-- Every field is parsed twice: with the english configuration, so that
-- "migrated" finds "migration", and with the simple configuration, so that a
-- partly typed last word can be prefix matched. english stems such as 'migrat'
-- are not prefixes of what people type ("migrati"), which is why simple is
-- needed as well.
--
-- Weights: A title or name, B the main secondary field, C notes and long text.
-- Tag names are combined with wins at query time, because a generated column
-- cannot read another table.
--
-- Compensation and applications.salary are never indexed. Nor are costs,
-- credential URLs, job URLs or review packet documents.

-- Parses one field into weighted english and simple lexemes. Only the first
-- 100,000 characters are parsed so a very long note cannot exceed the 1 MB
-- tsvector limit and make the row unwritable. Every name is schema qualified
-- so the function behaves the same whatever the caller's search_path.
CREATE FUNCTION search_weighted_vector(body text, weight "char")
RETURNS tsvector
LANGUAGE sql
IMMUTABLE
PARALLEL SAFE
AS $$
    SELECT pg_catalog.setweight(
               pg_catalog.to_tsvector('pg_catalog.english'::pg_catalog.regconfig,
                                      pg_catalog.left(COALESCE(body, ''), 100000)),
               weight)
        || pg_catalog.setweight(
               pg_catalog.to_tsvector('pg_catalog.simple'::pg_catalog.regconfig,
                                      pg_catalog.left(COALESCE(body, ''), 100000)),
               weight)
$$;

ALTER TABLE wins ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    search_weighted_vector(title, 'A')
    || search_weighted_vector(description, 'B')
) STORED;
CREATE INDEX idx_wins_search ON wins USING GIN (search_vector);

ALTER TABLE jobs ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    search_weighted_vector(title, 'A')
    || search_weighted_vector(company, 'B')
    || search_weighted_vector(responsibilities, 'C')
    || search_weighted_vector(notes, 'C')
) STORED;
CREATE INDEX idx_jobs_search ON jobs USING GIN (search_vector);

ALTER TABLE certifications ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    search_weighted_vector(name, 'A')
    || search_weighted_vector(provider, 'B')
    || search_weighted_vector(study_notes, 'C')
) STORED;
CREATE INDEX idx_certifications_search ON certifications USING GIN (search_vector);

ALTER TABLE skills ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    search_weighted_vector(name, 'A')
    || search_weighted_vector(category, 'B')
    || search_weighted_vector(notes, 'C')
) STORED;
CREATE INDEX idx_skills_search ON skills USING GIN (search_vector);

-- salary, job_url, source and location are deliberately left out.
ALTER TABLE applications ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    search_weighted_vector(title, 'A')
    || search_weighted_vector(company, 'B')
    || search_weighted_vector(notes, 'C')
) STORED;
CREATE INDEX idx_applications_search ON applications USING GIN (search_vector);

-- document is a snapshot of win text and is deliberately left out.
ALTER TABLE review_packets ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    search_weighted_vector(title, 'A')
    || search_weighted_vector(role_label, 'B')
    || search_weighted_vector(intro, 'C')
    || search_weighted_vector(goals, 'C')
) STORED;
CREATE INDEX idx_review_packets_search ON review_packets USING GIN (search_vector);

ALTER TABLE tags ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    search_weighted_vector(name, 'A')
) STORED;
CREATE INDEX idx_tags_search ON tags USING GIN (search_vector);
