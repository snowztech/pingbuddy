# Changelog

Notable changes to PingBuddy. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed

- The install script fits in on a server that already runs other apps. When a proxy holds ports 80 and 443, it sets PingBuddy up behind it and prints the line to add, with the Caddyfile lines when that proxy is Caddy. When 8080 is taken, it picks the next free port.

## [0.1.0] - 2026-12-05

The first release of PingBuddy as a self-hosted tool: one binary with the dashboard built in, and one SQLite file for data.

### Added

- **Monitors.** HTTP(S) checks every 5 minutes, with an expected status and text. Down only after a few failed tries, one alert per outage, a notice when it's back. 90 days of history and a 24-hour response chart. Paste several URLs at once to add them all.
- **Alerts** on Discord, Slack, email (Resend or any SMTP server) and webhooks. Channels have names and a Test button.
- **Status pages.** As many as you like, each with its own monitors, order, names, logo and link back to your site. Light and dark, 90 days of history and the last 14 days of incidents. A page can live on its own domain, like status.acme.com, with a Check domain button that says what's left.
- **Heartbeats.** A cron job or script pings its own URL each time it works, and PingBuddy alerts when a ping is late.
- **Scheduled jobs.** PingBuddy calls a URL on a schedule, as a GET or a POST with a body and headers. A failed run alerts every channel.
- **Built-in HTTPS.** Set `DOMAIN` and PingBuddy gets free Let's Encrypt certificates for the dashboard and every status page domain. Or run it behind your own proxy.
- **Install** with Docker Compose, `docker run`, or `install.sh` on a Linux server, which sets up a systemd service. A setup code from the log guards the first account.
- **Updates.** Settings says when a new version is out, with the command for your install. A switch turns the daily check off. The install script says which version it updated from and to.
- **Your data.** Choose how long history is kept, see the database size, download a backup from Settings or with `pingbuddy backup`, and clear history while keeping your setup.
- **Account.** Change your password from Settings. Forgot password? sends a code by email, or prints it in the log. `pingbuddy reset-password` works on the server too.
- `pingbuddy healthcheck` for Docker, and `/healthz` for outside monitors.

[Unreleased]: https://github.com/snowztech/pingbuddy/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/snowztech/pingbuddy/releases/tag/v0.1.0
