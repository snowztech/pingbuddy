# Roadmap

PingBuddy watches your websites and runs your scheduled jobs, from one binary on your own server. It tells you when something stops working, before your users do.

It started as a hosted SaaS. It is becoming an open source, self-hosted tool under `snowztech/pingbuddy`. The hosted version had one paying user, and the people it is built for (indie hackers, small teams, anyone with a VPS and a few side projects) would rather run it themselves.

## What we are aiming for

The bar is tools like Uptime Kuma, Gatus and PocketBase. What they get right:

- **Running in a minute.** One command, no config file, a first-run screen that asks for an account and the setup code from the log.
- **The UI is the product.** Fast, clean, works on a phone.
- **Never confusing.** Good defaults, one obvious way to do each thing, no setting you have to understand before it works. When in doubt, leave the option out.
- **Trust.** No false alerts, one alert per outage, upgrades that never lose data.
- **Easy to extend.** Adding a notification channel is one file and a doc entry.
- **Easy to find.** A README with a GIF, a live demo, real docs.

We don't try to beat Uptime Kuma at uptime. PingBuddy's angle is **uptime and scheduled jobs in one place**, managed from the UI, an API or a YAML file. Today people combine Kuma with Healthchecks and a crontab for that.

## How it ships

```
docker run -d -p 8080:8080 -v pingbuddy:/data ghcr.io/snowztech/pingbuddy
```

Or Docker Compose, or `install.sh`, which runs the binary under systemd. Everything lives in one SQLite file, so a backup is one file. Your own domain and HTTPS come from PingBuddy itself (set `DOMAIN`), or from whatever proxy you already run (Caddy, Traefik, Coolify).

## Phase 1: one binary

Move from two services (Next.js app + Go monitor) and MongoDB to a single Go binary that serves the UI.

- [x] **New repo** `snowztech/pingbuddy`.
- [ ] **Archive the old repos.** Archive `pingbuddy-app` and `pingbuddy-monitor` with a pointer to it.
- [x] **Monitor first.** Bring the Go monitor over and swap MongoDB for SQLite (`modernc.org/sqlite`, no CGO). Migrations are SQL files embedded in the binary. Keep the one-alert-per-outage fix from pingbuddy-monitor#4.
- [x] **API.** The Next.js server actions become JSON endpoints in the Go server. There are about 17 of them.
- [x] **Auth.** Password + session cookie in Go. First launch asks you to create the admin account. No next-auth, no OAuth.
- [x] **UI.** Move the dashboard from Next.js to Vite + React on `@snowztech/ui`. Built into `web/dist` and embedded with `go:embed`.
- [x] **Public status pages** at `/status/<address>`, with the monitors you pick.
- [x] **No billing.** Stripe and the plan limits go. Git history keeps them if a cloud version ever happens.
- [ ] **Dogfood.** Run it on our own VPS, move our monitors over, shut down Render.

## Phase 2: v1.0, a monitor you can trust

Small scope, done well.

**Checks**
- [x] HTTP(S) with an expected status (like 200) and text the page must contain (like `ok`).
- [ ] TCP port open.
- [x] SSL certificate expiry, alert 14 and 3 days before.
- [x] Heartbeats: your backup script or external cron calls a PingBuddy URL when it finishes, and you get an alert when the call doesn't come in time.

**Scheduled jobs**
- [x] Call a URL on a schedule (presets or a cron expression), as a GET or a POST with headers, keep the run history, alert when a run fails.

**Alerts**
- [x] Down only after N failed checks in a row, so one bad request doesn't wake anyone.
- [x] One alert per outage and a recovery notice when it's back.
- [ ] A cooldown when a site flaps.
- [x] Channels: email (Resend or SMTP), Discord, Slack, custom webhook. Each one is a file implementing a small `Notifier` interface.
- [ ] Telegram and ntfy.

**Outages as incidents**
- [ ] One record per outage: when it started, when it ended, the error it saw. Alerts and status pages read from it.

**Status pages**
- [x] One page can group several monitors, with current status and 7, 30 or 90 days of history for each.
- [x] A logo and a link back to your site.
- [x] Custom domain per page, with the DNS record to add and a check that says what's left.
- [x] Built-in HTTPS: set `DOMAIN` and PingBuddy gets its own certificates, for the dashboard and every status page domain. For people with no proxy.
- [x] An uptime badge for READMEs.

**Run it for real**
- [x] Install in one command: Docker Compose, Docker, or `install.sh` with systemd. A setup code guards the first account.
- [x] Forgot password from the sign-in page, with a code by email or from the log. `pingbuddy reset-password` as a fallback.
- [x] `/healthz` that reads the database, for Docker and outside monitors.
- [ ] REST API with personal tokens, so a deploy script can pause checks while it ships.
- [ ] Optional `pingbuddy.yaml` to declare monitors and jobs in git. The UI shows them as read-only.
- [x] **Your data.** History retention (90 days by default, changed in Settings), a Data screen with the database size and oldest check, and a one-click backup of the SQLite file. The data folder stays `DATA_DIR`.
- [ ] Export and import of all settings as JSON.
- [ ] Watch the watcher: PingBuddy can ping an outside heartbeat URL every minute, so you know if PingBuddy itself goes down.

**Quality**
- [ ] Tests for what decides whether someone gets woken up: scheduling, the up/down state machine, alert dedupe.
- [ ] Migrations tested on upgrade from the previous release.

## Phase 3: launch

- [x] Releases: binaries for Linux, macOS (amd64, arm64) and a Docker image on `ghcr.io`, on every tag.
- [x] Tag v0.1.0.
- [x] Semver and a CHANGELOG.
- [x] Settings says when a new version is out, with the update command for your install. Off with one switch.
- [ ] README with a GIF, a 60-second install, screenshots.
- [ ] A public demo instance, reset every night.
- [x] Docs and a site at [pingbuddy.snowztech.com](https://pingbuddy.snowztech.com): install, reverse proxy, config reference, troubleshooting.
- [ ] Docs: adding a notifier.
- [ ] One-click templates for Coolify and Dokploy.
- [x] CONTRIBUTING.md.
- [ ] A few `good first issue` tickets (new notifiers are perfect for this).
- [ ] Post on r/selfhosted and Show HN.

## After v1

Driven by what users ask for. The likely candidates:

- **MCP server.** Everything you do in the dashboard, from your coding agent: add monitors, pause checks during a deploy, ask "what happened last night?". A thin layer over the API.
- **A first look at each incident.** On an outage, collect the evidence (status code, start of the error page, DNS, certificate, who served it) and put a one-line summary at the top of the alert. Bring your own API key. AI never decides whether something is up.
- **Slow is a kind of down.** Alert when response time stays above a threshold for a few checks.
- **Maintenance windows.** Mute alerts during planned work and show it on the status page.
- **Status page subscribers.** Email updates for visitors who subscribe, and a short note on each incident.
- **More checks.** DNS records, domain expiry, ping.
- **Postgres** as an option for people who want it.
- **Remote probes.** A small agent you run on a second server, so a check is down only when both places agree.

## Not planned

- Logs, traces, APM or Grafana-style metrics dashboards. PingBuddy watches from the outside, like your users do.
- On-call schedules and escalations.
- Teams and roles before v1. One admin is enough for a self-hosted tool to start.
- A chat assistant in the dashboard.
- A hosted cloud version for now. If the project gets traction, it would be a separate deployment of the same binary.
