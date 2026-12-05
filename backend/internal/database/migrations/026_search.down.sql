DROP INDEX IF EXISTS idx_tags_search;
DROP INDEX IF EXISTS idx_review_packets_search;
DROP INDEX IF EXISTS idx_applications_search;
DROP INDEX IF EXISTS idx_skills_search;
DROP INDEX IF EXISTS idx_certifications_search;
DROP INDEX IF EXISTS idx_jobs_search;
DROP INDEX IF EXISTS idx_wins_search;

ALTER TABLE tags DROP COLUMN IF EXISTS search_vector;
ALTER TABLE review_packets DROP COLUMN IF EXISTS search_vector;
ALTER TABLE applications DROP COLUMN IF EXISTS search_vector;
ALTER TABLE skills DROP COLUMN IF EXISTS search_vector;
ALTER TABLE certifications DROP COLUMN IF EXISTS search_vector;
ALTER TABLE jobs DROP COLUMN IF EXISTS search_vector;
ALTER TABLE wins DROP COLUMN IF EXISTS search_vector;

DROP FUNCTION IF EXISTS search_weighted_vector(text, "char");
