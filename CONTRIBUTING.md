# Contributing to tdarr-exporter

Thanks for your interest in improving `tdarr-exporter`. This guide covers local
development, the checks CI runs, and the commit/PR conventions the project
depends on.

## Prerequisites

- **Go 1.26+** (the module targets `go 1.26`; CI uses the toolchain pinned in
  `go.mod`). `task ci` runs the race detector, which also needs a C compiler on
  Linux.
- **Development tools** — [`mise.toml`](mise.toml) pins their versions, and CI
  uses the same `golangci-lint`:
  - [go-task](https://taskfile.dev/docs/installation) runs the local workflows,
    which are defined in `Taskfile.yml`, not a `Makefile`. Run `task --list` for
    the full set; the task definitions are the source of truth.
  - [golangci-lint](https://golangci-lint.run/docs/welcome/install/local/) is
    used by `task lint` and `task ci`.
  - [air](https://github.com/air-verse/air) is used by `task dev`.
- **Docker** with [Compose](https://docs.docker.com/compose/install/) — only for
  the local Tdarr and the image tasks.

The easiest way to get the tools is
[mise](https://mise.jdx.dev/getting-started.html), which installs the pinned
versions:

```bash
mise trust               # allow this repo's mise.toml
mise install --locked    # install the tools and check them against mise.lock
```

[Activate mise](https://mise.jdx.dev/getting-started.html#activate-mise) in your
shell to put them on your `PATH`, or put `mise exec --` before a command, such as
`mise exec -- task ci`.

If you already use mise for other tools, `mise install --locked` can stop with
"not in the lockfile" for one of those. Name this repo's tools instead:
`mise install --locked air golangci-lint task`.

mise is optional. You can install the tools yourself, but other versions can give
different results from CI.

To change a tool's version, edit `mise.toml`, run `mise lock` and commit both
files. Renovate does the same for new releases.

## Local development

The exporter polls a Tdarr instance's HTTP API on each `/metrics` scrape, so
running it locally needs a Tdarr. [`compose.yaml`](compose.yaml) has a throwaway
one.

1. Copy `.env.example` to `.env`. It already points at the local Tdarr. If you
   have a `.env`, keep it and change `TDARR_URL` and `TDARR_API_KEY` to the values
   in the example. Git and Docker builds ignore `.env`.
2. `task dev:up` — start the local Tdarr with three small sample files, and wait
   until it is ready. The first run downloads about 1 GB. The files stay queued,
   so the numbers don't change.
3. `task dev` — live-reload loop (via `air`), loading env from `.env`.
4. `task curl` — hit the local `/metrics` endpoint (port 9090) to see the
   exported series.
5. `task dev:down` — remove the local Tdarr and its data.

To see a running worker, keep `task dev` running and use `task dev:encode`. It
encodes a clip for about two minutes, or for as long as you set, such as
`task dev:encode SECONDS=30`. When it finishes, the overall totals update first,
and `tdarr_library_*` can take
[about another minute](docs/metrics-internals.md#library-stats-can-lag-the-global-totals).

The Tdarr web UI is at <http://localhost:18265>. Log in as `admin` with the
password in `compose.yaml`. Only your computer can reach it. It uses port 18265
because Tdarr's own default, 8265, may be taken by one you already run. All
worktrees share this one Tdarr, so `task dev:down` removes it for all of them,
and so can `task dev:up` from a branch with another Tdarr version.

To use your own Tdarr instead, set `TDARR_URL` in `.env`, and `TDARR_API_KEY` if
it has authentication turned on. `task dev:up`, `dev:encode` and `dev:down` never
touch it.

To test the Docker image, run `task dev:docker`. It uses `.env`, except that the
local Tdarr needs another URL, because `localhost` inside a container is not your
computer:

```bash
task dev:docker TDARR_URL=http://tdarr:8265
```

If `.env` holds your own Tdarr's key, put `TDARR_API_KEY=tapi_local_dev_only` in
front of that command.

Lint and the normal tests need neither a `.env` nor a Tdarr instance. The
[integration tests](#integration-tests) start the local Tdarr themselves.

Git worktrees don't include ignored files. Keep `.env` in your main checkout and
run `task worktree:setup` in each worktree to copy it there.

## Testing

- `task test` — run all tests, except the integration tests below.
- `task test:race` — all tests with the race detector.
- `task test:cover` — tests with a per-function coverage summary.
- Run a single test directly:
  `go test ./internal/collector/ -run TestName -count=1 -v`.

Test conventions used throughout the repo:

- Test observable behavior (inputs → outputs, side effects, error conditions),
  not internal implementation details.
- Deterministic and parallelizable: no `time.Sleep`-based synchronization, no
  reliance on map iteration order, no shared mutable state between tests. The
  integration tests have to wait for Tdarr, so they poll with a time limit.
- Table-driven subtests (`t.Run`) for input variations of the same behavior.
- Mock at system boundaries (network, disk) using the in-repo fakes, not between
  internal packages.

### Integration tests

`task test:integration` checks the metrics against a real Tdarr. The saved
responses in the other tests can't show that Tdarr changed its API. CI runs it on
every pull request that changes more than docs, including Renovate's Tdarr updates.

It starts the local Tdarr, encodes a 30-second clip and runs
[`integration_test.go`](internal/collector/integration_test.go). That takes about
a minute and a half, mostly waiting for
[Tdarr's library stats](docs/metrics-internals.md#library-stats-can-lag-the-global-totals).
Tdarr keeps running afterwards, so remove it with `task dev:down`.

- It uses the Tdarr that all worktrees share, and stops if an encode is already
  running there.
- It never uses `TDARR_URL` from `.env`, so it can't reach your own Tdarr. Without
  `TEST_TDARR_URL`, which the task sets, `task test` and `task ci` skip this test.
- The free Tdarr can't produce everything. Stream stats, audio codecs, health
  checks, and flow, plugin and GPU workers are only tested with saved responses.

## CI gates

Before pushing, run the aggregate gate:

```bash
task ci
```

`task ci` runs the same checks as CI's `test` job, in order:

1. `go fmt` — must leave no diff.
2. `go mod tidy` — must leave no diff.
3. `golangci-lint` (CI uses the version in `mise.toml`).
4. `go test ./... -race` with coverage.

A change should land `task ci` green locally before it goes up for review. CI also
runs the [integration tests](#integration-tests), which `task ci` leaves out because
they need Docker. Run them yourself if you change what the exporter reads from Tdarr.

CI skips all of these tests when a pull request only changes Markdown files,
`examples/` or the license. If they ever become required to merge, replace that
filter with a job that checks the changed files and an `if:` on the test jobs.
GitHub leaves a required check
[pending](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/collaborating-on-repositories-with-code-quality-features/troubleshooting-required-status-checks#handling-skipped-but-required-checks)
when its whole workflow is skipped, but a job skipped by `if:` passes.

## Commit conventions

The project uses [Conventional Commits](https://www.conventionalcommits.org/) —
**release-please** parses them to generate `CHANGELOG.md`, bump the version, and
cut tags. Getting the type right is what determines the release.

- `feat:` — a new feature (MINOR bump).
- `fix:` — a bug fix (PATCH bump).
- `refactor:`, `chore:`, `ci:`, `docs:`, `test:` — no version bump.
- Append `!` to any type (e.g. `feat!:`) for a breaking change (MAJOR bump). A
  `BREAKING CHANGE:` footer does the same. Use these deliberately — either one
  forces a major release.

Do **not** hand-edit `CHANGELOG.md` or version files; release-please owns them.

## Pull requests

- Work on a branch; include the issue number where one exists.
- For anything bigger than a small fix, open an issue first so we can agree on
  the approach.
- PR descriptions should state what changed (facts, plus any assumptions or
  unknowns) and why, and include a test plan / verification steps. Skip
  auto-generated stats (lines changed, file counts).
- Keep `examples/` (the Grafana dashboard and `alerts.yaml`) in sync when you
  change metric names, types, or semantics.
- After a release that changes `examples/dashboard.json`, a maintainer uploads it
  by hand as a new revision of
  [Grafana dashboard 20388](https://grafana.com/grafana/dashboards/20388).

## Using AI tools

AI-assisted contributions are welcome, but human review is still required.
Please read, understand and test your changes before opening a pull request, and
be ready to explain them. A maintainer reviews every pull request before it is
merged.

Guidance for coding agents is in `AGENTS.md`.

## Metric semantics

Several `tdarr_*` metric behaviors look like bugs but are intentional (Tdarr is
closed-source; the behaviors were derived empirically). Before changing any
metric name, type, or scale, read `docs/metrics-internals.md` — it holds the
evidence and the rationale. Breaking-change history lives in `README.md`.
