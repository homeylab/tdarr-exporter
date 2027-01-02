# tdarr-exporter

A Prometheus exporter for [Tdarr](https://github.com/HaveAGitGat/Tdarr). Each `/metrics` scrape calls a Tdarr instance's HTTP API and turns the responses into `tdarr_*` metrics. There is no background polling. It ships as a single Go binary, a distroless Docker image and a Helm chart (in a separate repo).

## Commands

Tasks are in `Taskfile.yml` ([go-task](https://taskfile.dev)); run `task --list` for all of them.

- **Full check:** `task ci` runs `go fmt`, `go mod tidy`, `golangci-lint` and the tests with `-race`, like CI's `test` job. Run it before pushing.
- **Integration tests:** `task test:integration` checks the metrics against the local Tdarr below, which it starts and leaves running. Takes about 90 seconds and needs Docker. Run it after changing what the exporter reads from Tdarr. CI runs it on every pull request that changes more than docs.
- **Tools:** `mise.toml` pins `task`, `air` and the `golangci-lint` that CI also uses. Setup is in `CONTRIBUTING.md`.
- **Single test:** `go test ./internal/collector/ -run TestName -count=1 -v`
- **Live run:** `task dev`, then `task curl` to read the local `/metrics` on port 9090. It reads the Tdarr set in `.env`.
- **Local Tdarr:** `task dev:up` starts a throwaway one with sample files, `task dev:encode` gives it a running worker, and `task dev:down` removes it. Needs Docker. All worktrees share it, so check that nobody else is using it before `dev:down`.

In a git worktree, run `task worktree:setup` to copy `.env` from the main checkout. That one may point at the user's own Tdarr. If there is none to copy, or you need the local Tdarr, copy `.env.example` instead. Never print the values in `.env`.

## Metrics

Some metrics look wrong but are intentional, such as mixed gauges and counters, signed sizes, and whole numbers stored as `float64`. **Read `docs/metrics-internals.md` before changing a metric's name, type, unit or labels, or the fields in `tdarr_models.go`.**

## Commits and pull requests

Read `CONTRIBUTING.md` before committing or opening a pull request. The commit type decides the release version.
