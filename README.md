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

PingBuddy watches your websites and APIs, keeps an eye on your cron jobs, and tells you on Discord, Slack, email or a webhook when something stops working. Before your users do.

It runs as a single Go binary with the dashboard built in. Data lives in one SQLite file. No database to set up, no Node, no config file to start.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/monitors-dark.png">
    <img src="assets/screenshots/monitors-light.png" alt="The Monitors page: four sites with their status, last 24 hours of checks, uptime and response time">
  </picture>
</p>

> [!NOTE]
> PingBuddy is being rebuilt as a self-hosted tool, and the first release isn't out yet. Until it is, [build it from source](#build-from-source). [ROADMAP.md](ROADMAP.md) shows where it's at.

## What it does

- **Uptime checks.** Your sites and APIs, over HTTP(S), with an expected status and text if you want them.
- **Status pages.** A public page for one or several services, with your logo, on your own domain like `status.acme.com` if you like.
- **Heartbeats.** Your backup script or cron job pings PingBuddy when it works. No ping in time, you get an alert.
- **Scheduled jobs.** PingBuddy calls a URL on a schedule, as a GET or a POST with a body and headers like `Authorization`, and keeps the history.
- **Alerts you can trust.** Down only after a few failed tries in a row, one alert per outage, a notice when it's back.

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

## Install

Pick one.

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

### First login

Open `http://your-server:8080` and create your account. It asks for a **setup code**, so nobody who finds your server before you can claim it. The install script prints the code. With Docker, run `docker logs pingbuddy`.

### Your own domain

Point a domain like `pingbuddy.example.com` at your server with a DNS record. Then pick one:

**PingBuddy does HTTPS.** For a server with nothing else on ports 80 and 443. Set `DOMAIN` and PingBuddy gets a free certificate from Let's Encrypt and renews it on its own. With the install script, run it again with your domain:

```sh
curl -fsSL https://raw.githubusercontent.com/snowztech/pingbuddy/main/install.sh | DOMAIN=pingbuddy.example.com sh
```

With Docker Compose, put `DOMAIN=pingbuddy.example.com` in `.env` and switch the ports in `compose.yaml` to `80:80` and `443:443`.

**Your proxy does HTTPS.** If Caddy, Traefik, Coolify or Dokploy already runs on the server, leave `DOMAIN` out and point the proxy at port 8080. With [Caddy](https://caddyserver.com), this is the whole `Caddyfile`:

```
pingbuddy.example.com {
	reverse_proxy localhost:8080
}
```

## Using it

### Monitors

Paste a URL and press **Watch**. Paste several at once to add them all. PingBuddy checks each one every 5 minutes and alerts you when it stops answering. Add an alert channel under Settings, or nobody hears about an outage.

### Status pages

Under **Status**, make a page and pick the monitors it shows. Visitors see each service's status and 90 days of history, never your URLs or errors. A page lives at `/status/<address>` on your PingBuddy.

To put it on its own domain, like `status.acme.com`, fill in the page's **Domain** section and save. It then shows you the DNS record to add, and the line for your proxy if you use one. When PingBuddy does HTTPS, the DNS record is all it takes. **Check domain** tells you what's left, or that it's working. On that domain, visitors only ever see the status page, never your dashboard.

### Heartbeats

For a cron job or script PingBuddy can't call, flip it around: the job pings PingBuddy each time it works. Under **Jobs**, choose **Add job**, then **Wait for a ping**. Pick the same schedule as the job and how late it may run. PingBuddy gives you a command to add to the end of the job's line:

```
0 3 * * *  /usr/local/bin/backup.sh && curl -fsS -m 10 --retry 3 https://pingbuddy.example.com/ping/<token>
```

The `&&` means a failed run doesn't ping. A missed ping alerts every channel, and the next ping tells you it works again.

### Scheduled jobs

Under **Jobs**, choose **Add job**, then **Call a URL**. PingBuddy calls it on the schedule you pick, keeps the last 100 runs, and alerts every channel when a run fails.

### Forgot your password?

Click **Forgot password?** on the sign-in page. The reset code goes to your email if email is set up, and always to PingBuddy's log (`docker logs pingbuddy`, `journalctl -u pingbuddy`, or the logs tab in Coolify). No access to either? `pingbuddy reset-password` on the server prints a new password.

## Configuration

Everything has a default, so none of these are needed to start. With Compose they go in an `.env` file next to `compose.yaml`, see [.env.example](.env.example). With the install script they're in `/etc/pingbuddy/pingbuddy.env`.

| Variable | Default | What it does |
| --- | --- | --- |
| `DOMAIN` | | Your dashboard's domain, when PingBuddy does HTTPS itself on ports 80 and 443. Leave it out behind a proxy. |
| `PORT` | `8080` | Port the dashboard listens on, when `DOMAIN` isn't set. |
| `DATA_DIR` | `data`, `/data` in Docker | Where `pingbuddy.db` lives. Back up this folder. |
| `EMAIL_FROM` | | Address email alerts and password reset codes come from, like `alerts@your-domain.com`. |
| `RESEND_API_KEY` | | Send email through [Resend](https://resend.com). The easiest way to get email working. |
| `SMTP_HOST` | | Or send through any SMTP server instead. |
| `SMTP_PORT` | `587` | `587` for STARTTLS, `465` for TLS. |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | | SMTP login. |

Email is optional. Without it, PingBuddy still alerts on Discord, Slack and webhooks, and a password reset code shows up in its log.

## Updating

Your monitors, history and settings carry over: PingBuddy updates its database on start. [Release notes](https://github.com/snowztech/pingbuddy/releases) say what changed.

- **Docker Compose:** `docker compose pull && docker compose up -d`
- **Docker:** `docker pull ghcr.io/snowztech/pingbuddy`, then remove the container and run the same `docker run` again. The `pingbuddy` volume keeps your data.
- **Install script:** run it again. It keeps your settings in `/etc/pingbuddy/pingbuddy.env`.

When a new version is out, Settings says so and shows the command for your install. To know, PingBuddy asks GitHub once a day. You can turn that off in Settings.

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

## Who watches PingBuddy?

If the server running PingBuddy goes down, it can't tell you. Two ways to cover that:

- Make a scheduled job that calls a heartbeat service, like [healthchecks.io](https://healthchecks.io), every minute. When the calls stop, it alerts you.
- Point another uptime service at `https://pingbuddy.example.com/healthz`. It answers `ok`, or `503` when PingBuddy can't read its database.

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
