-- Jobs can POST a body and send headers, for endpoints behind a token or that only run on POST.
ALTER TABLE jobs ADD COLUMN method TEXT NOT NULL DEFAULT 'GET';
ALTER TABLE jobs ADD COLUMN body TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN headers TEXT NOT NULL DEFAULT '';
