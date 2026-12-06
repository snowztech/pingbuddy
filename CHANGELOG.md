# Changelog

Notable changes to PingBuddy. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed

- PingBuddy has a website and docs at [pingbuddy.snowztech.com](https://pingbuddy.snowztech.com), and a shorter install command: `curl -fsSL https://pingbuddy.snowztech.com/install.sh | sh`. Settings and the install script show it too.

## [0.1.4] - 2026-12-06

### Added

- Update from the dashboard. On script installs, Settings has an Update button: PingBuddy installs the latest release, restarts, and the page reloads on the new version. Installs from before this get the button after one more update by hand.
- Certificate expiry warnings. An https monitor alerts 14 and 3 days before its certificate expires, once each, and starts over when it's renewed. The monitor page shows when it expires, and the list flags it in the last 14 days.

### Changed

- Buttons show a spinner while they work, like Save, Check now and Send test, instead of switching to "Saving…".
- The install script puts the previous version back when a new one doesn't start.
- Status badges carry the PingBuddy mark before "status".

## [0.1.3] - 2026-12-05

### Added

- A monitor's Status pages dialog links to each page it's on, so you can open it and see how it looks.
- Monitors can have a name, like "API" or "Farol relay". It shows in the list, in alerts and as the default name on status pages. Leave it empty to keep showing the URL.
- A status page with a logo uses it as its browser tab icon.
- A README badge for each status page, with the Markdown ready to copy from the page's settings. It shows "up" or how many services are down, and links to the page.

### Changed

- Settings → Logs dims the times and shows failures in red.

### Fixed

- An address typed without http:// or https://, like localhost:3000, a private IP or a Docker service name, gets http:// instead of https://. Before, it showed as down.
- A check that gets a plain HTTP answer on https:// now says so, instead of a TLS error.
- Settings → Logs no longer fills up with TLS errors from bots scanning the server.
- A failed Discord, Slack or webhook alert no longer writes the channel's URL, and so its token, to the logs.
- Site icons fill their box instead of sitting small inside a frame.
- Sites that refuse unknown clients, like Wikipedia, now show their icon, and the 404 hint finds their health page.

## [0.1.2] - 2026-12-05

### Added

- When a monitor gets a 404 on a homepage, it looks for a health page like `/healthz` and offers to watch that instead.
- Settings → Server → Logs shows PingBuddy's recent log lines in the dashboard, for every kind of install.
- A Check now button next to "Check for updates", so you don't wait a day to see a new version.

### Changed

- Version, updates, HTTPS and logs moved from Account to a new Server section in Settings.
- Alert lines in the log say why a check failed.

### Fixed

- Site icons come from the icon a site declares in its HTML, or from its parent domain, so far fewer monitors show a letter.
- The response chart shows the first check as a dot instead of nothing.

## [0.1.1] - 2026-12-05

### Added

- Set up email from the dashboard: your first Email channel asks for a Resend API key or SMTP server, and Settings → Email changes it later. It sends a test email before saving. `RESEND_API_KEY` and `SMTP_*` still work and win when set.
- Email errors say what Resend or the mail server said, like an unverified domain or a wrong password.

## [0.1.0] - 2026-12-05

The first release of PingBuddy as a self-hosted tool: one binary with the dashboard built in, and one SQLite file for data.

### Added

- **Monitors.** HTTP(S) checks every 5 minutes, with an expected status and text. Down only after a few failed tries, one alert per outage, a notice when it's back. 90 days of history and a 24-hour response chart. Paste several URLs at once to add them all.
- **Alerts** on Discord, Slack, email (Resend or any SMTP server) and webhooks. Channels have names and a Test button.
- **Status pages.** As many as you like, each with its own monitors, order, names, logo and link back to your site. Light and dark, 90 days of history and the last 14 days of incidents. A page can live on its own domain, like status.acme.com, with a Check domain button that says what's left.
- **Heartbeats.** A cron job or script pings its own URL each time it works, and PingBuddy alerts when a ping is late.
- **Scheduled jobs.** PingBuddy calls a URL on a schedule, as a GET or a POST with a body and headers. A failed run alerts every channel.
- **Built-in HTTPS.** Set `DOMAIN` and PingBuddy gets free Let's Encrypt certificates for the dashboard and every status page domain. Or run it behind your own proxy.
- **Install** with Docker Compose, `docker run`, or `install.sh` on a Linux server, which sets up a systemd service. On a server that already runs other apps, the script puts PingBuddy behind their proxy and says what to add. A setup code from the log guards the first account.
- **Updates.** Settings says when a new version is out, with the command for your install. A switch turns the daily check off. The install script says which version it updated from and to.
- **Your data.** Choose how long history is kept, see the database size, download a backup from Settings or with `pingbuddy backup`, and clear history while keeping your setup.
- **Account.** Change your password from Settings. Forgot password? sends a code by email, or prints it in the log. `pingbuddy reset-password` works on the server too.
- `pingbuddy healthcheck` for Docker, and `/healthz` for outside monitors.

[Unreleased]: https://github.com/snowztech/pingbuddy/compare/v0.1.4...HEAD
[0.1.4]: https://github.com/snowztech/pingbuddy/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/snowztech/pingbuddy/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/snowztech/pingbuddy/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/snowztech/pingbuddy/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/snowztech/pingbuddy/releases/tag/v0.1.0
