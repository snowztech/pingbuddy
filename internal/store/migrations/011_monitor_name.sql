-- A name people know a monitor by, like "Farol relay". Empty shows the URL.
ALTER TABLE monitors ADD COLUMN name TEXT NOT NULL DEFAULT '';
