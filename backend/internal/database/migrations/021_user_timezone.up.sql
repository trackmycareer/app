-- IANA time zone name (for example Europe/London) captured from the browser.
-- NULL means unknown: day and week boundaries then fall back to UTC. The
-- application validates the name with time.LoadLocation before writing it.
ALTER TABLE users ADD COLUMN timezone VARCHAR(64);
