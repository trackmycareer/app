-- Lets a review packet be limited to the wins of one role. role_job_id is the
-- live link; role_label is a "Title, Company" snapshot taken on every save.
-- Deleting the role sets role_job_id to NULL but keeps the snapshot, so a
-- packet whose role is gone (role_job_id NULL, role_label set) can be told
-- apart from one that was never limited (both NULL) and never silently widens
-- to every win in the period. The application checks that the role belongs to
-- the packet's owner, which the foreign key alone cannot express.
ALTER TABLE review_packets
    ADD COLUMN role_job_id UUID REFERENCES jobs(id) ON DELETE SET NULL,
    ADD COLUMN role_label  VARCHAR(512),
    ADD CONSTRAINT review_packets_role_has_label
        CHECK (role_job_id IS NULL OR role_label IS NOT NULL);

-- Supports the ON DELETE SET NULL lookup when a role is deleted, which would
-- otherwise scan every packet. Almost all packets have no role, hence partial.
CREATE INDEX idx_review_packets_role ON review_packets(role_job_id)
    WHERE role_job_id IS NOT NULL;
