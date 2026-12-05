-- Jobs can POST a body, for endpoints that only run on POST.
ALTER TABLE jobs ADD COLUMN method TEXT NOT NULL DEFAULT 'GET';
ALTER TABLE jobs ADD COLUMN body TEXT NOT NULL DEFAULT '';
