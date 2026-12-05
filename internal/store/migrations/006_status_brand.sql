-- A logo and a link back to the company's site, shown at the top of a status page.
ALTER TABLE status_pages ADD COLUMN logo_url TEXT NOT NULL DEFAULT '';
ALTER TABLE status_pages ADD COLUMN site_url TEXT NOT NULL DEFAULT '';
