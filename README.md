<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
    <img src="assets/logo-light.svg" width="96" alt="PingBuddy logo: a ring, dashed on one side and solid on the other, around an arrow pointing up">
  </picture>
</p>

<h1 align="center">PingBuddy</h1>

<p align="center">Uptime checks and scheduled jobs for your side projects, from one binary on your own server.</p>

<p align="center"><a href="https://pingbuddy.snowztech.com"><b>Website</b></a> · <a href="https://pingbuddy.snowztech.com/docs"><b>Docs</b></a> · <a href="https://github.com/snowztech/pingbuddy/releases">Releases</a></p>

<p align="center">
    <a href="https://github.com/snowztech/pingbuddy/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/snowztech/pingbuddy/ci.yml?branch=main&style=flat&logo=github&label=CI" alt="CI"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-green?style=flat" alt="License"></a>
    <a href="https://pingbuddy.lucasnp.dev/status/pingbuddy"><img src="https://pingbuddy.lucasnp.dev/api/status/pingbuddy/badge.svg" alt="Status"></a>
</p>

PingBuddy watches your websites and APIs, keeps an eye on your cron jobs, and tells you on Discord, Slack, email or a webhook when something stops working. Before your users do.

It runs as a single Go binary with the dashboard built in. Data lives in one SQLite file. No database to set up, no Node, no config file to start.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/monitors-dark.png">
    <img src="assets/screenshots/monitors-light.png" alt="The Monitors page: four sites with their status, last 24 hours of checks, uptime and response time">
  </picture>
</p>

## What it does

- **Uptime checks.** Your sites and APIs, over HTTP(S), with an expected status and text if you want them. A warning 14 and 3 days before a certificate expires.
- **Status pages.** A public page for one or several services, with your logo, on your own domain like `status.acme.com` if you like.
- **Heartbeats.** Your backup script or cron job pings PingBuddy when it works. No ping in time, you get an alert.
- **Scheduled jobs.** PingBuddy calls a URL on a schedule, as a GET or a POST with a body and headers like `Authorization`, and keeps the history.
- **Alerts you can trust.** Down only after a few failed tries in a row, one alert per outage, a notice when it's back.
- **Set up from the dashboard.** Email sending, custom domains with automatic HTTPS, updates and logs. No config file to edit.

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
  <tr>
    <td width="50%">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/jobs-dark.png">
    <img src="assets/screenshots/jobs-light.png" alt="The Jobs page: scheduled POST and GET calls with their last status, and a nightly backup that pings in">
  </picture>
    </td>
    <td width="50%">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/screenshots/domain-dark.png">
    <img src="assets/screenshots/domain-light.png" alt="Putting a status page on status.acme.com: one CNAME record to add, then PingBuddy gets the HTTPS certificate">
  </picture>
    </td>
  </tr>
  <tr>
    <td align="center">Scheduled calls and cron jobs that check in, in one list.</td>
    <td align="center">Your own domain: one DNS record, HTTPS comes on its own.</td>
  </tr>
</table>

## Install

On a Linux server, with a domain pointed at it:

```sh
curl -fsSL https://pingbuddy.snowztech.com/install.sh | DOMAIN=pingbuddy.example.com sh
```

It runs PingBuddy as a service and prints a **setup code**. Open `https://pingbuddy.example.com`, enter the code to create your account, then add an alert channel under Settings → Alerts and press **Test**.

No domain yet? Leave `DOMAIN=` out and open `http://your-server:8080`. Or run it with Docker:

```sh
docker run -d --name pingbuddy -p 8080:8080 -v pingbuddy:/data ghcr.io/snowztech/pingbuddy
```

The setup code is in `docker logs pingbuddy`.

## Updating

Your monitors, history and settings carry over.

- **Install script:** press **Update** in Settings, or run the install command again.
- **Docker Compose:** `docker compose pull && docker compose up -d`
- **Docker:** `docker pull ghcr.io/snowztech/pingbuddy`, then remove the container and run the same `docker run` again. The `pingbuddy` volume keeps your data.

Settings tells you when a new version is out. [Release notes](https://github.com/snowztech/pingbuddy/releases) say what changed.

## Docs

Everything else is at [pingbuddy.snowztech.com/docs](https://pingbuddy.snowztech.com/docs):

- [Other ways to install](https://pingbuddy.snowztech.com/docs#other-installs): Docker Compose, Coolify, Dokploy, from source
- [Behind your proxy](https://pingbuddy.snowztech.com/docs#proxy): Caddy, Traefik or nginx already on the server
- [Alerts](https://pingbuddy.snowztech.com/docs#alerts), [monitors](https://pingbuddy.snowztech.com/docs#monitors), [heartbeats](https://pingbuddy.snowztech.com/docs#heartbeats), [scheduled jobs](https://pingbuddy.snowztech.com/docs#jobs) and [status pages](https://pingbuddy.snowztech.com/docs#status-pages)
- [Updating](https://pingbuddy.snowztech.com/docs#updating), [backups and your data](https://pingbuddy.snowztech.com/docs#data), [configuration](https://pingbuddy.snowztech.com/docs#configuration)
- [If something's off](https://pingbuddy.snowztech.com/docs#troubleshooting)

The site lives in [`site/`](site), so a fix to the docs is a pull request like any other.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Ideas and bugs go in [issues](https://github.com/snowztech/pingbuddy/issues).

## License

[MIT](LICENSE)
