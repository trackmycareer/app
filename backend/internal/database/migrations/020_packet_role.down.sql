DROP INDEX IF EXISTS idx_review_packets_role;

ALTER TABLE review_packets
    DROP CONSTRAINT IF EXISTS review_packets_role_has_label,
    DROP COLUMN IF EXISTS role_label,
    DROP COLUMN IF EXISTS role_job_id;
