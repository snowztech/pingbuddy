-- A status page can live on its own domain, like status.acme.com.
ALTER TABLE status_pages ADD COLUMN domain TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX status_pages_domain ON status_pages (domain) WHERE domain != '';
