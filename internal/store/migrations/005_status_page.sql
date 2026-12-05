-- Public status pages. Each shows the monitors you pick, in your order and
-- under the names you give them.
CREATE TABLE status_pages (
    id INTEGER PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE status_page_monitors (
    page_id INTEGER NOT NULL REFERENCES status_pages (id) ON DELETE CASCADE,
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL,
    PRIMARY KEY (page_id, monitor_id)
);
