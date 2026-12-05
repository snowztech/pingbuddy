# Changelog

Notable changes to PingBuddy. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- The dashboard: monitors with 90-day history and a 24-hour response chart, scheduled jobs with their run history, and alert channels you can test. Light and dark, works on a phone, built into the binary.
- Settings → Data: choose how long history is kept (90 days by default), see the database size, and download a backup while PingBuddy runs.
- A public status page at `/status`. Pick the monitors and the title in Settings.
- `pingbuddy backup <file>` for scheduled backups from cron.
- Delete all history, or clear one monitor's, while keeping your setup.
