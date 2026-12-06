# Contributing

Thanks for helping. Small, focused pull requests are the easiest to review and merge. For a new feature, open an issue first: [ROADMAP.md](ROADMAP.md) lists what's planned and what's not.

PingBuddy should stay easy to use and never confusing. Good defaults beat new settings. If a change adds an option, say in the PR why a default can't do the job.

## Run it

You need Go 1.26 or later, and Node 24 for the dashboard.

```sh
git clone https://github.com/<you>/pingbuddy && cd pingbuddy
make web   # build the dashboard once, so the binary can embed it
make run   # the server and API on http://localhost:8080
```

Working on the dashboard? Keep `make run` going and run `make dev` in a second terminal. Open `http://localhost:5173`: it reloads as you edit and sends `/api` to the Go server.

The dashboard lives in `web/`. It uses [@snowztech/ui](https://github.com/snowztech/ui) for every control, so reach for a library component before writing your own, and use its `--sn-*` tokens for colors and spacing so light and dark both work.

## Before you open a PR

```sh
make test
make lint
```

- Branch from `main`. One change per PR.
- Commits are one line in the Conventional Commits style: `fix(alerts): send one alert per outage`.
- If users would notice the change, add a line under **Unreleased** in `CHANGELOG.md`.
- For UI changes, add a screenshot.
- Changes to checks or alerts need a test. That code decides whether someone gets woken up at night.

## Writing

Docs, comments and PRs are short and plain.

- Say what changed and why, in a few sentences. Skip summaries of the diff, headings for one line of text, and lists of every file touched.
- Comments explain why, not what the code does.
- Plain words. No em dashes.

AI tools are welcome. You're responsible for what they write: read it, trim it and test it before you open the PR.

## Website and docs

[pingbuddy.snowztech.com](https://pingbuddy.snowztech.com) is the `site/` folder: plain HTML on [@snowztech/ui-css](https://www.npmjs.com/package/@snowztech/ui-css), no build step. The docs are `site/docs.html`. Spotted a mistake? Fix it there and open a PR.

To preview, run `python3 -m http.server -d site 8000` and open `http://localhost:8000/docs.html`. When it's merged to main, the Site workflow publishes it.

A change people would notice in the dashboard should update the docs in the same PR.

## Where to start

Issues labeled [good first issue](https://github.com/snowztech/pingbuddy/labels/good%20first%20issue) are small and well scoped. A new notification channel is a good first PR once the `Notifier` interface lands.

## Releasing

1. In a PR, rename **Unreleased** in `CHANGELOG.md` to the new version and date, like `## [0.2.0] - 2027-01-15`, and add a new empty **Unreleased** above it. Update the compare links at the bottom.
2. Once it's merged, tag main: `git tag v0.2.0 && git push --tags`.

The Release workflow builds the binaries and the Docker image, and publishes the release with that version's changelog section as its notes. A tag with a dash, like `v0.2.0-beta.1`, makes a prerelease that Settings and the install script don't offer.
