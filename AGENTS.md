# tdarr-exporter

A Prometheus exporter for [Tdarr](https://github.com/HaveAGitGat/Tdarr). Each `/metrics` scrape calls a Tdarr instance's HTTP API and turns the responses into `tdarr_*` metrics. There is no background polling. It ships as a single Go binary, a distroless Docker image and a Helm chart (in a separate repo).

## Commands

Tasks are in `Taskfile.yml` ([go-task](https://taskfile.dev)); run `task --list` for all of them.

- **Full check:** `task ci` runs the same checks as CI (`go fmt`, `go mod tidy`, `golangci-lint`, tests with `-race`). Run it before pushing. Lint needs Docker.
- **Single test:** `go test ./internal/collector/ -run TestName -count=1 -v`
- **Live run:** `task dev`, then `task curl` to read the local `/metrics` on port 9090. It needs `TDARR_URL` in `.env`.

In a git worktree, run `task worktree:setup` to copy `.env` from the main checkout. If there is none to copy, skip live runs and say so. Never print the values in `.env`.

## Metric behavior that looks wrong but isn't

Tdarr is closed-source, so these were worked out from real responses. **Read `docs/metrics-internals.md` before changing what any metric means.**

- Global `tdarr_*` totals are **gauges**, but per-library `tdarr_library_*_completed_total` are **counters**.
- `size_diff_bytes` is **signed**: positive means space saved.
- `stream_stats_bit_rate` is in **bits** per second, not bytes.
- `library_name` is only on `tdarr_library_info`. Other per-library series use `library_id`.
- `flow_worker="false"` during a worker's "Scanning" phase is expected.
- Numeric fields in `tdarr_models.go` are `float64` because some Tdarr instances send integers as `847.0` (#126). Don't change them to `int`.

## Also

- Tdarr API paths are fixed in `getDefaults` (`internal/config`) on purpose. Don't make them configurable.
- Read `CONTRIBUTING.md` before committing or opening a pull request. The commit type decides the release version.
