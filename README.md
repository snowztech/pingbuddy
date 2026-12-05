<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
    <img src="assets/logo-light.svg" width="96" alt="PingBuddy logo: a ring, dashed on one side and solid on the other, around an arrow pointing up">
  </picture>
</p>

<h1 align="center">PingBuddy</h1>

<p align="center">Uptime checks and scheduled jobs for your side projects, from one binary on your own server.</p>

<p align="center">
    <a href="https://github.com/snowztech/pingbuddy/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/snowztech/pingbuddy/ci.yml?branch=main&style=flat&logo=github&label=CI" alt="CI"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-green?style=flat" alt="License"></a>
</p>

PingBuddy watches your websites and APIs, runs your cron jobs, and tells you on Discord, Slack, email or a webhook when something stops working. Before your users do.

It runs as a single Go binary with the dashboard built in. Data lives in one SQLite file. No database to set up, no Node, no config file to start.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/monitors-dark.png">
    <img src="assets/screenshots/monitors-light.png" alt="The Monitors page: four sites with their status, last 24 hours of checks, uptime and response time">
  </picture>
</p>

> [!NOTE]
> PingBuddy is being rebuilt. It started as a hosted SaaS (a Next.js app and a Go monitor on MongoDB) and is moving to this repo as a self-hosted tool. It is not ready to install yet. [ROADMAP.md](ROADMAP.md) shows where it's at.

## Install

Once the first release is out, pick one:

**Docker Compose**, which is also how Coolify and Dokploy run it:

```sh
curl -O https://raw.githubusercontent.com/snowztech/pingbuddy/main/compose.yaml
docker compose up -d
```

**Docker:**

```sh
docker run -d --name pingbuddy -p 8080:8080 -v pingbuddy:/data ghcr.io/snowztech/pingbuddy
```

**A Linux server without Docker:**

```sh
curl -fsSL https://raw.githubusercontent.com/snowztech/pingbuddy/main/install.sh | sh
```

It checks the download, installs the binary, and runs PingBuddy as a systemd service that starts on boot. Run it again to upgrade. On macOS it installs the binary only.

Then open `http://your-server:8080` and create your account. It asks for a setup code, so nobody who finds the server first can claim it. The install script prints the code. With Docker, it's in `docker logs pingbuddy`.

For your own domain with HTTPS, put PingBuddy behind the proxy you already run. A status page can have its own domain too, like `status.acme.com`: set it in the page's Domain section, which shows the DNS record to add and checks it works. With [Caddy](https://caddyserver.com), that's all of your `Caddyfile`:

```
status.example.com {
	reverse_proxy localhost:8080
}
```

Forgot your password? Click **Forgot password?** on the sign-in page. The reset code goes to your email if email is set up, and always to PingBuddy's log (`docker logs pingbuddy`, `journalctl -u pingbuddy`, or the logs tab in Coolify). No access to either? `pingbuddy reset-password` on the server prints a new password.

## What it does

- **Uptime checks.** HTTP(S) with an expected status and text. TCP ports and SSL expiry are coming soon.
- **Heartbeats.** Your backup script calls a URL when it finishes. No call in time, you get an alert.
- **Scheduled jobs.** Call a URL on a schedule, as a GET or a POST with a body and headers like `Authorization`, keep the run history, and hear about it when a run fails.
- **Alerts you can trust.** Down only after a few failed tries in a row, one alert per outage, a notice when it's back. Telegram and ntfy are coming soon.
- **Status pages.** A public page for one or several services.
- **API and config as code** *(coming soon)*. Manage everything from scripts, or declare it in a `pingbuddy.yaml`.

<table>
  <tr>
    <td width="50%">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/monitor-dark.png">
    <img src="assets/screenshots/monitor-light.png" alt="One monitor: uptime over 24 hours, 7 and 30 days, a response time chart and 90 days of history">
  </picture>
    </td>
    <td width="50%">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/status-page-dark.png">
    <img src="assets/screenshots/status-page-light.png" alt="A public status page with a company logo, one service down, and 90 days of history for each service">
  </picture>
    </td>
  </tr>
  <tr>
    <td align="center">Every check, with response times and 90 days of history.</td>
    <td align="center">A public status page, with your logo, for your users.</td>
  </tr>
</table>

## Configuration

Everything has a default, so none of these are needed to start. With Compose they go in an `.env` file next to `compose.yaml`, see [.env.example](.env.example). With the install script they're in `/etc/pingbuddy/pingbuddy.env`.

| Variable | Default | What it does |
| --- | --- | --- |
| `PORT` | `8080` | Port the dashboard listens on. |
| `DATA_DIR` | `data`, `/data` in Docker | Where `pingbuddy.db` lives. Back up this folder. |
| `EMAIL_FROM` | | Address email alerts and password reset codes come from, like `alerts@your-domain.com`. |
| `RESEND_API_KEY` | | Send email through [Resend](https://resend.com). The easiest way to get email working. |
| `SMTP_HOST` | | Or send through any SMTP server instead. |
| `SMTP_PORT` | `587` | `587` for STARTTLS, `465` for TLS. |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | | SMTP login. |

Email is optional. Without it, PingBuddy still alerts on Discord, Slack and webhooks, and a password reset code shows up in its log.

## Your data

Everything PingBuddy knows is in one SQLite file, `pingbuddy.db` in `DATA_DIR`. Settings → Data shows how big it is and how far back it goes.

- **History** is kept for 90 days by default. Pick 7 days to a year in Settings. Older checks and job runs are deleted every hour.
- **Backup:** Settings → Download backup gives you a copy that's safe to take while PingBuddy runs. For a nightly backup, run the same thing from cron:

  ```sh
  # Docker
  docker exec pingbuddy pingbuddy backup /data/backup-$(date +%F).db
  # Binary, with the same DATA_DIR the server uses
  DATA_DIR=/var/lib/pingbuddy pingbuddy backup /backups/pingbuddy-$(date +%F).db
  ```

  Copying the folder by hand works too, but only while PingBuddy is stopped.
- **Restore:** stop PingBuddy, put the backup in `DATA_DIR` as `pingbuddy.db`, and start it again.
- **Start fresh:** Settings → Delete all history wipes every check and job run but keeps your monitors, jobs and channels. A single monitor has Clear history in its menu.
- **Move it:** stop PingBuddy, move the folder, point `DATA_DIR` at the new place, start it again.

## Heartbeats

For a cron job or script PingBuddy can't call, flip it around: the job pings PingBuddy when it works. Under Jobs, choose Add job, then Wait for a ping. Pick the same schedule as the job and how late it may run. PingBuddy shows a ping command to add to the end of the job's line:

```
0 3 * * *  /usr/local/bin/backup.sh && curl -fsS -m 10 --retry 3 https://status.example.com/ping/<token>
```

The `&&` means a failed run doesn't ping. A missed ping alerts every channel, and the next ping that comes tells you it works again.

## Who watches PingBuddy?

If the server running PingBuddy goes down, it can't tell you. Two ways to cover that:

- Make a job that calls a heartbeat service, like [healthchecks.io](https://healthchecks.io), every minute. When the calls stop, it alerts you.
- Point another uptime service at `https://your-pingbuddy/healthz`. It answers `ok`, or `503` when PingBuddy can't read its database.

## Build from source

You need Go 1.26 or later and Node 24 for the dashboard.

```sh
git clone https://github.com/snowztech/pingbuddy && cd pingbuddy
make build && bin/pingbuddy
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Ideas and bugs go in [issues](https://github.com/snowztech/pingbuddy/issues).

## License

[MIT](LICENSE)
