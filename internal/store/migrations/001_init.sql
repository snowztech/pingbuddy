-- Times are unix seconds, in UTC.

CREATE TABLE monitors (
    id               INTEGER PRIMARY KEY,
    url              TEXT    NOT NULL,
    interval_minutes INTEGER NOT NULL DEFAULT 5 CHECK (interval_minutes >= 1),
    expect_status    INTEGER NOT NULL DEFAULT 0, -- 0 means any 2xx, 3xx, 401 or 403
    expect_body      TEXT    NOT NULL DEFAULT '',
    paused           INTEGER NOT NULL DEFAULT 0,
    status           TEXT    NOT NULL DEFAULT 'pending',
    next_check       INTEGER NOT NULL DEFAULT 0,
    created_at       INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE checks (
    id          INTEGER PRIMARY KEY,
    monitor_id  INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    at          INTEGER NOT NULL,
    up          INTEGER NOT NULL,
    response_ms INTEGER NOT NULL,
    error       TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX checks_monitor_at ON checks (monitor_id, at);

CREATE TABLE jobs (
    id         INTEGER PRIMARY KEY,
    url        TEXT    NOT NULL,
    schedule   TEXT    NOT NULL,
    enabled    INTEGER NOT NULL DEFAULT 1,
    next_run   INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE job_runs (
    id          INTEGER PRIMARY KEY,
    job_id      INTEGER NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    at          INTEGER NOT NULL,
    ok          INTEGER NOT NULL,
    status_code INTEGER NOT NULL DEFAULT 0,
    response_ms INTEGER NOT NULL,
    error       TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX job_runs_job ON job_runs (job_id, id);

CREATE TABLE channels (
    id         INTEGER PRIMARY KEY,
    kind       TEXT    NOT NULL, -- discord, slack, webhook or email
    target     TEXT    NOT NULL, -- a webhook URL or an email address
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
