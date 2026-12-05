-- A heartbeat is a job PingBuddy doesn't run: the job pings /ping/<token> when
-- it's done, and PingBuddy alerts when a ping is late. Its url stays empty.
ALTER TABLE jobs ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN token TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN grace_minutes INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX jobs_token ON jobs (token) WHERE token != '';
