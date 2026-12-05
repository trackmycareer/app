DELETE FROM notifications WHERE type = 'review_upcoming';
DROP INDEX IF EXISTS idx_notifications_job;
DROP INDEX IF EXISTS uq_notifications_dedup_key;
ALTER TABLE notifications
    DROP CONSTRAINT IF EXISTS notifications_link_is_path,
    DROP COLUMN IF EXISTS dedup_key,
    DROP COLUMN IF EXISTS link,
    DROP COLUMN IF EXISTS related_job_id;
CREATE UNIQUE INDEX uq_notifications_reminder_dedup
    ON notifications(related_certification_id, type, reminder_for_date)
    WHERE related_certification_id IS NOT NULL;
