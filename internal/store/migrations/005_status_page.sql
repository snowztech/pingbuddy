-- Monitors shown on the public status page. Off by default, so nothing goes
-- public until you pick it.
ALTER TABLE monitors ADD COLUMN public INTEGER NOT NULL DEFAULT 0;
