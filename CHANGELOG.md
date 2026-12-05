# Changelog

Notable changes to PingBuddy. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Settings says when a new version is out, with the command that updates your install. PingBuddy asks GitHub once a day, and a switch in Settings turns that off.
- The install script says which version it updated from and to.
- Built-in HTTPS: set `DOMAIN` and PingBuddy gets free Let's Encrypt certificates for the dashboard and every status page domain, so no proxy is needed. The install script takes `DOMAIN=` too.
- `pingbuddy healthcheck`, which Docker now uses, so the health check works with or without `DOMAIN`.
- Status pages can live on their own domain, like status.acme.com. The page editor shows the DNS record and proxy line to add, and a Check domain button says what's left.
- Heartbeats: a cron job or script pings its own URL each time it works, and PingBuddy alerts when a ping is late. Add one under Jobs with Wait for a ping.
- Creating the first account asks for a setup code from PingBuddy's log, so nobody who finds a fresh install can claim it.
- Paste several URLs into Watch at once to add them all.
- Three ways to install: `compose.yaml` with an `.env.example`, `docker run`, or `install.sh` for a Linux server, which sets up a systemd service.
- Forgot password? on the sign-in page: a one-time code by email, or from PingBuddy's log when email isn't set up. `pingbuddy reset-password` on the server works too.
- A job that fails sends an alert to every channel, and another when it works again.
- Email through Resend with just `RESEND_API_KEY` and `EMAIL_FROM`, or through any SMTP server.
- The dashboard: monitors with 90-day history and a 24-hour response chart, scheduled jobs with their run history, and alert channels you can test. Light and dark, works on a phone, built into the binary.
- Settings → Data: choose how long history is kept (90 days by default), see the database size, and download a backup while PingBuddy runs.
- Public status pages, in their own tab. Make as many as you like, pick their monitors, order them and name them the way visitors know them. A monitor's menu shows which pages it's on.
- Change your password from Settings → Account. Other devices get signed out.
- Status pages can show your logo and a link back to your site, follow the visitor's light or dark theme, and list the last 14 days of incidents, built from the checks with nothing to write by hand.
- Alert channels can have a name, like #ops, so two Discord or Slack channels are easy to tell apart. Click a name in Settings to change it.
- Jobs can send a POST with a body, and headers like `Authorization` for endpoints behind a token. A JSON body goes out as JSON, anything else as plain text.
- `pingbuddy backup <file>` for scheduled backups from cron.
- Delete all history, or clear one monitor's, while keeping your setup.
