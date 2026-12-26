# Collector

How to change and test the code in `internal/collector`. Read [`metrics-internals.md`](metrics-internals.md) before changing what a metric means.

## Conventions

- **Adding a metric:** add the field, build it with `newGauge` or `newCounter` in `newTdarrCollectorWithAPI`, append it to `c.descsList`, and emit it in the matching `emit*` method. Choose gauge or counter only in the constructor. `TestDescribe_EmitsAllDescs` checks that every metric is described.
- **`tdarr_up`** is 1 only if the whole scrape worked. An API error, a parse error or a failed fetch for one library sets it to 0. `Collect` also recovers from panics and reports 0 instead of crashing. This is separate from Prometheus's own `up`.
- **Concurrency:** a worker pool fetches per-library stats (`fetchPies`, `getLibStats`), sized by `HTTP_MAX_CONCURRENCY`. `TdarrLibStatsCache` skips that fetch when neither the totals nor the library list has changed (`shouldRefetch`).
- **Statuses:** Tdarr returns free-form strings. `normalizePieStatuses` maps them to a fixed set and fills missing ones with zero, so every series exists on every scrape. Unknown statuses are still emitted, logged as warnings and counted in `tdarr_unknown_status_total`.
- **Numbers from the API** are `float64`, even counts, PIDs and timestamps. Tdarr may send `847.0`, which fails to decode as an `int` (#126). Format numeric labels with `strconv.FormatFloat(x, 'f', -1, 64)`.
- **Errors** wrap `ErrUpstream` or `ErrParse` together with the cause (`%w: %w`), so `errors.Is` works on both.

## Tests

- Use the in-memory fake of `tdarrAPI` (`fake_api_test.go`) through `newTdarrCollectorWithAPI`. Mock only there; no HTTP test server is needed.
- `tdarr_golden_test.go` compares the full output with `testdata/expected_output.txt`. When you change metrics on purpose, update that file and `collectorMetricNames` together.
- Fixtures in `internal/collector/testdata/` are based on real Tdarr responses.
