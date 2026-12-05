-- Notifications can point at any destination, not only a certificate.
-- link is an in-app path the client navigates to; dedup_key replaces the
-- certificate-only unique index as the scheduler's idempotency anchor.
ALTER TABLE notifications
    ADD COLUMN related_job_id UUID REFERENCES jobs(id) ON DELETE CASCADE,
    ADD COLUMN link           VARCHAR(512),
    ADD COLUMN dedup_key      VARCHAR(200),
    -- A same-origin path only: no scheme-relative "//host", no backslash
    -- (browsers treat "/\host" like "//host") and no control characters. A
    -- LIKE pattern cannot express the backslash rule safely, because backslash
    -- is LIKE's escape character, so strpos is used instead.
    ADD CONSTRAINT notifications_link_is_path
        CHECK (link IS NULL OR (
            link LIKE '/%'
            AND link NOT LIKE '//%'
            AND strpos(link, E'\\') = 0
            AND link !~ '[[:cntrl:]]'
        ));

UPDATE notifications
SET link = '/certifications/' || related_certification_id::text || '/edit'
WHERE related_certification_id IS NOT NULL;

-- to_char rather than ::text so the key does not depend on the DateStyle
-- setting; it must match the key the application writes (YYYY-MM-DD).
UPDATE notifications
SET dedup_key = 'cert:' || related_certification_id::text || ':' || type || ':'
    || to_char(reminder_for_date, 'YYYY-MM-DD')
WHERE related_certification_id IS NOT NULL AND reminder_for_date IS NOT NULL;

DROP INDEX IF EXISTS uq_notifications_reminder_dedup;
CREATE UNIQUE INDEX uq_notifications_dedup_key ON notifications(dedup_key)
    WHERE dedup_key IS NOT NULL;
CREATE INDEX idx_notifications_job ON notifications(related_job_id)
    WHERE related_job_id IS NOT NULL;
