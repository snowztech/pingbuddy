# Changelog

Notable changes to PingBuddy. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- The dashboard: monitors with 90-day history and a 24-hour response chart, scheduled jobs with their run history, and alert channels you can test. Light and dark, works on a phone, built into the binary.
- Settings → Data: choose how long history is kept (90 days by default), see the database size, and download a backup while PingBuddy runs.
- Public status pages, in their own tab. Make as many as you like, pick their monitors, order them and name them the way visitors know them. A monitor's menu shows which pages it's on.
- Change your password from the account menu. Other devices get signed out.
- `pingbuddy backup <file>` for scheduled backups from cron.
- Delete all history, or clear one monitor's, while keeping your setup.
