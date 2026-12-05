-- A name tells two channels of the same kind apart, like #ops and #alerts.
ALTER TABLE channels ADD COLUMN name TEXT NOT NULL DEFAULT '';
