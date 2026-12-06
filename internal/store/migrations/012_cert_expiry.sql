-- When a monitor's TLS certificate expires, from its last check, and the last
-- warning sent for it: 14 or 3 days before, 0 for none yet.
ALTER TABLE monitors ADD COLUMN cert_expires INTEGER NOT NULL DEFAULT 0;
ALTER TABLE monitors ADD COLUMN cert_warned INTEGER NOT NULL DEFAULT 0;
