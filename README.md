# tdarr-exporter

> [!NOTE]
> This documentation tracks the `main` branch and may describe unreleased changes.
> For docs matching your installed version, use the branch/tag dropdown to switch to your release tag. See [Releases](https://github.com/homeylab/tdarr-exporter/releases) for the list of published versions.

- [tdarr-exporter](#tdarr-exporter)
  - [Background](#background)
  - [Usage](#usage)
    - [Binary](#binary)
    - [Docker](#docker)
    - [Helm](#helm)
  - [Configuration](#configuration)
  - [Library Stats and Concurrency](#library-stats-and-concurrency)
  - [Dashboard](#dashboard)
  - [Development](#development)
    - [Prerequisites](#prerequisites)
    - [Local Config](#local-config)
    - [Common Tasks](#common-tasks)
  - [Breaking Updates](#breaking-updates)

## Background
`tdarr-exporter` is a Prometheus collector for [Tdarr](https://github.com/HaveAGitGat/Tdarr) and provides the following as Prometheus metrics:

1. General instance and library statistics (as shown in Tdarr's statistics page).
2. Current queues and counts.
3. Progress updates for running transcode and health check jobs.

Some samples below from Grafana, check `examples/` for more samples and a complete view of metrics. For notes on why some metrics behave the way they do (counter vs gauge totals, size-diff sign, worker classification), see [`docs/metrics-internals.md`](docs/metrics-internals.md).
<img src="./examples/images/demo-1.png" alt="overview" width="1050"/>
<img src="./examples/images/demo-3.png" alt="overview" width="1050"/>
<img src="./examples/images/demo-5.png" alt="overview" width="1050"/>

Progress updates are provided for following:
1. CPU/GPU Flow plugin jobs
2. CPU/GPU Classic plugin jobs
3. CPU/GPU health check jobs

Inspired by exportarr and qbittorrent-exporter projects. I wanted to have everything in Grafana so I don't have to check everywhere.

## Usage
`tdarr-exporter` can be run from in the following ways:

1. Docker container
2. Executable binary
3. Helm chart (K8)

`tdarr-exporter` shuts down gracefully on `SIGINT`, `SIGTERM`, `SIGQUIT`, and `SIGHUP` (a second signal forces an immediate exit). There is no config file to reload, so `SIGHUP` is treated the same as the others — a graceful shutdown, exit code 0 — rather than the reload-on-hangup convention some daemons use.

### Binary
Each tagged release will include executable binaries under the `assets` section of the release notes. This can be downloaded and run directly, see [configuration](#configuration) section for more details on run options.

`./tdarr-exporter -url=example.com`

A variety of platforms (`darwin`, `linux`, `freebsd`, `openbsd`) are supported and include `386`, `amd64`, and `arm64` variants.

### Docker
Docker images are provided for `linux/amd64` and `linux/arm64` variants only at the moment.

| tag | description |
| --- | ----------- |
| `latest` | Latest stable release and is updated with each new release. |
| `X.X.X`  | Semantic versioned releases are also provided if preferred for stability or other reasons. |
| `main` | This tag reflects the `main` branch of this repository and may not be stable |

To run this image, the `URL` should be provided, and more options can be supplied if needed. See [configuration](#configuration) section for more details.

`docker run -e TDARR_URL=example.com -p 9090:9090 homeylab/tdarr-exporter:latest`

Or with Docker Compose:

```yaml
services:
  tdarr-exporter:
    image: homeylab/tdarr-exporter:latest
    restart: unless-stopped
    environment:
      # Your Tdarr's address, with http:// or https://. Don't use localhost here. If Tdarr is in the
      # same Compose file, use its service name.
      TDARR_URL: http://tdarr:8265
      # Only needed if Tdarr has authentication turned on. Set it in a .env file next to this one.
      TDARR_API_KEY: ${TDARR_API_KEY:-}
    ports:
      - "9090:9090"
```

### Helm
`tdarr-exporter` can be deployed to Kubernetes using the provided Helm chart. The chart is available in a separate [repository](https://github.com/homeylab/helm-charts/tree/main/charts/tdarr-exporter).

## Configuration
`tdarr-exporter` accepts the following variables for configuration via the cli or environment variables.

Example
```bash
$ ./tdarr-exporter -h
  -api_key string
        api token for tdarr instance if authentication is enabled
  -http_max_concurrency int
        maximum number of concurrent http requests to make when requesting per Library stats (default 3)
  -http_timeout_seconds int
        total time budget in seconds for an http request to the tdarr instance, including transport-level retries and backoff (a low value can silently truncate retries) (default 15)
  -instance_name string
        set to customize the tdarr_instance label (defaults to the url hostname); helpful when running multiple exporters and/or multiple tdarr instances on one host
  -library_stats_cache_seconds int
        how long to reuse each library's stats, in seconds, 0 to fetch them on every scrape; mainly useful with tdarr versions before 3.05.00
  -listen_address string
        network interface address for the exporter's http server to listen on, ex: 127.0.0.1 or :: (default "0.0.0.0")
  -log_level string
        log level to use, see link for possible values: https://pkg.go.dev/github.com/rs/zerolog#Level (default "info")
  -prometheus_path string
        path to use for prometheus exporter (default "/metrics")
  -prometheus_port string
        port for prometheus exporter (default "9090")
  -url string
        valid url for tdarr instance, ex: https://tdarr.somedomain.com
  -verify_ssl
        verify ssl certificates from tdarr (default true)
  -version
        print version information and exit
```

A valid URL for the tdarr instance must be provided and can include protocol (`http/https`) and port if needed.

| Property          |  Environment Variable | Default    | Description |
| ----------------- | --------------------- | ---------- | ----------- |
| `url`             | `TDARR_URL`           | `NONE`     | This is a required property and must be provided. If no protocol is provided (`http/https`), defaults to using `https`. Examples: `tdarr.example.com`, `http://tdarr.example.com`, `http://tdarr.localdomain:8266`. |
| `api_key`         | `TDARR_API_KEY`       | `NONE`     | API token for tdarr instance if authentication is enabled. |
| `http_max_concurrency` | `HTTP_MAX_CONCURRENCY` | `3`     | Maximum number of concurrent http requests to make when requesting per Library stats. See [Library Stats and Concurrency](#library-stats-and-concurrency) for more. |
| `http_timeout_seconds` | `HTTP_TIMEOUT_SECONDS` | `15`     | Total time budget, in seconds, for a single http request to the tdarr instance — this is the whole exchange, including transport-level retries and their backoff (currently 1s then 3s, 2 retries). A value too low for your instance can silently truncate those retries rather than give up cleanly. |
| `library_stats_cache_seconds` | `LIBRARY_STATS_CACHE_SECONDS` | `0` | How long to reuse each library's stats, in seconds. `0` turns this off. Mainly useful for Tdarr before `3.05.00`, see [Library Stats and Concurrency](#library-stats-and-concurrency). |
| `log_level`       | `LOG_LEVEL`           | `info`     | Log level to use: `debug`, `info`, `warn`, `error`. |
| `verify_ssl`      | `VERIFY_SSL`          | `true`     | Whether or not to verify ssl certificates. |
| `listen_address`  | `LISTEN_ADDRESS`      | `0.0.0.0`  | Network interface address for the exporter's http server to bind. Set to `127.0.0.1` to only accept local connections (e.g. behind a reverse proxy), or an IPv6 address such as `::`. |
| `prometheus_port` | `PROMETHEUS_PORT`     | `9090`     | Which port for server to use to serve metrics |
| `prometheus_path` | `PROMETHEUS_PATH`     | `/metrics` | Which path to serve metrics on. |
| `instance_name`   | `INSTANCE_NAME`       | url hostname | Overrides the `tdarr_instance` label carried by the exporter's own metrics (`tdarr_*`, `tdarr_exporter_build_info`, and the `promhttp_*` handler counters); the generic `go_*` and `process_*` runtime metrics are unlabeled. Defaults to the url hostname; set it to disambiguate multiple exporters and/or multiple Tdarr instances running on the same host. |
| `version`         | —                     | `false`    | Print version information and exit. Flag only (`-version`), no environment variable. |

If the URL is a valid URL, the hostname inside the URL will be used to identify the instance in the metrics as `tdarr_instance` label, i.e. `https://tdarr.example.com` will be shown as `tdarr.example.com` in the metrics (if using version `v1.2.0` or later). To override this (for example when two Tdarr instances share a hostname on different ports, or you run multiple exporters), set `instance_name` / `INSTANCE_NAME`.

If using authentication with Tdarr, an API key must be provided. Follow instructions [here](https://docs.tdarr.io/docs/other/authentication) to generate or use an existing API key.

## Library Stats and Concurrency
Each scrape asks Tdarr for every library's stats, one API call per library.

- **Tdarr `3.05.00` or later:** calls are fast, but `tdarr_library_*` metrics can be up to about a minute behind the overall totals. Tdarr doesn't document this; it comes from [our tests](docs/metrics-internals.md#library-stats-can-lag-the-global-totals).
- **Tdarr `2.24.01` to `3.04.00`:** Tdarr recalculates the stats on every call, which takes longer the more files a library has. In our tests, a library of 12,000 files took about 2 seconds.

If scrapes are slow or time out, on any version:
- Raise `scrape_timeout` in Prometheus (default 10 seconds). It can't be longer than `scrape_interval`, so you may need to raise that too.
- Raise `http_timeout_seconds` if single requests to Tdarr time out.
- Raise `http_max_concurrency` gradually, up to your number of libraries.

If scrapes are still too slow on Tdarr before `3.05.00`, upgrade Tdarr if you can. Otherwise, set `library_stats_cache_seconds`, for example to `300`, to reuse library stats for that long:
- This also reduces load on Tdarr, but the first scrape, and one each time the cache expires, still take the full time.
- Library metrics can be as old as the setting.
- It also works on `3.05.00` or later and means fewer requests, but those calls are already fast, so you might not need it.

## Dashboard
Dashboard example can be found on Grafana's portal [here](https://grafana.com/grafana/dashboards/20388).
- Copy the ID `20388` and then import it in Grafana.
- Note: the latest published revision tracks the newest release. For earlier majors, import the archived dashboards from this repo: `archive/dashboard.v3.json` (`v3.X.X`), `archive/dashboard.v2.json` (`v2.X.X`), `archive/dashboard.v1.json` (`v1.X.X`).

Dashboard example is also provided in the `examples/dashboard.json` file in case the dashboard from [Grafana](https://grafana.com/grafana/dashboards/20388) is not available.
- In Grafana, add a new dashboard and then copy and paste the `dashboard.json` file contents.
- Use `archive/dashboard.v3.json` for a `v3.X.X` compatible dashboard
- Use `archive/dashboard.v2.json` for a `v2.X.X` compatible dashboard
- Use `archive/dashboard.v1.json` for a `v1.X.X` compatible dashboard

## Development

### Prerequisites
- Go
- [go-task](https://taskfile.dev) — replaces Makefile as the local task runner
- [air](https://github.com/air-verse/air) — live-reload for local dev (used by `task dev`)
- [golangci-lint](https://golangci-lint.run) — used by `task lint` and `task ci`
- Docker with Compose — only for the local Tdarr and the image tasks

[mise](https://mise.jdx.dev) can install these tools, except Go and Docker, in the versions this repo pins. It is optional. See [CONTRIBUTING.md](CONTRIBUTING.md#prerequisites) for setup.

### Local Config

Copy `.env.example` to `.env` (gitignored). It points at the throwaway Tdarr that `task dev:up` starts. To use your own instead, set `TDARR_URL`, and `TDARR_API_KEY` if it has authentication turned on. See [CONTRIBUTING.md](CONTRIBUTING.md#local-development).

### Common Tasks

| Task | Description |
| ---- | ----------- |
| `task dev:up` / `task dev:down` | Start or remove a throwaway local Tdarr with sample files |
| `task dev` | Live-reload dev loop (requires `.env` with `TDARR_URL`) |
| `task dev:encode` | Encode a test clip in the local Tdarr, to see a running worker |
| `task dev:docker` | Build local image and run it with the Tdarr in `.env` |
| `task dev:docker TDARR_URL=http://tdarr:8265` | Same, with the local Tdarr |
| `task test` | Run the tests that need no Tdarr |
| `task test:integration` | Test the metrics against the local Tdarr |
| `task ci` | Run fmt, mod-tidy check, lint, and race+coverage tests (CI aggregate) |

Run `task --list` to see all available tasks.

## AI assistance

This project is developed with help from AI coding tools. Human input and review are still required: a maintainer sets the direction, makes the design decisions, and reviews changes before they are merged.

## Breaking Updates
| Version | Target Version | Description |
| ------- | -------------- | ----------- |
| `v3.X.X` | `v4.0.0` | Library stats are fetched on every scrape by default instead of being cached. Existing settings stay the same, but with Tdarr before `3.05.00`, scrapes can be slower and may time out on large setups. See [Library Stats and Concurrency](#library-stats-and-concurrency).<br><br>The `tdarr_node_worker_job_start_timestamp_seconds`, `tdarr_node_worker_step_start_timestamp_seconds` and `tdarr_node_worker_status_timestamp_seconds` metrics are now in seconds. Before, they were in milliseconds by mistake. Import the new dashboard, and update your own queries if they expect milliseconds.<br><br>The `worker_connected` label is removed from `tdarr_node_worker_info`, because free Tdarr `2.72.01` and later no longer send it (Pro was not tested). |
| `v3.0.X` | `v3.1.0` | Removes the broken `tdarr_scrape_duration_seconds` metric (it reported the *previous* scrape's duration) — use Prometheus's built-in [`scrape_duration_seconds`](https://prometheus.io/docs/concepts/jobs_instances/#automatically-generated-labels-and-time-series). The Grafana dashboard's Scrape Duration panel is updated to use it. |
| `v2.X.X` | `v3.0.0` | `v3.0.0` aligns all metrics with Prometheus naming/typing best practice. Many metrics are renamed/retyped and the `library_name` label moves to `tdarr_library_info`. See the [`v3.0.0` release notes](https://github.com/homeylab/tdarr-exporter/releases/tag/v3.0.0) for the full migration guide. |
| `v1.X.X` | `v2.0.0` | `v2.0.0` introduces a considerable refactor of behavior and metrics. See the [`v2.0.0` release notes](https://github.com/homeylab/tdarr-exporter/releases/tag/v2.0.0) for all information. |
