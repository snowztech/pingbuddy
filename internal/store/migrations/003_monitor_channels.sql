-- A monitor alerts every channel unless it picks its own. "All" is a flag
-- rather than an empty list, so a channel added later reaches those monitors too.
ALTER TABLE monitors ADD COLUMN alert_all INTEGER NOT NULL DEFAULT 1;

CREATE TABLE monitor_channels (
    monitor_id INTEGER NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    channel_id INTEGER NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    PRIMARY KEY (monitor_id, channel_id)
);
