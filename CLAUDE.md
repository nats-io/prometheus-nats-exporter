# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

prometheus-nats-exporter is a Prometheus exporter for NATS server monitoring. It polls NATS server HTTP monitoring endpoints (varz, connz, subsz, routez, gatewayz, leafz, accstatz, accountz, healthz, jsz, ipqueuesz, and `/debug/vars` for expvarz) and exposes them in Prometheus format.

### Place in the ecosystem

- **Sibling project**: `nats-io/nats-surveyor` monitors NATS too, but via the NATS system account (`$SYS.REQ` messages, JSAPI advisories). This exporter is HTTP-poll only. Do **not** propose surveyor-style features (system account auth, advisory subscriptions) here — they belong in surveyor.
- **Deployment model**: One exporter sidecar per nats-server. Wired into `nats-io/k8s` Helm charts as a StatefulSet sidecar.
- **Grafana dashboards**: Pre-built JSON in `walkthrough/` (both `gnatsd`-prefixed and Helm `nats`-prefixed variants).

## Build and Test Commands

```bash
make build          # go build
make test           # go test -v -race -count=1 -parallel=1, one package at a time (test/, collector/, exporter/)
make test-cov       # same, plus collector.out and exporter.out coverage profiles
make lint           # go vet + golangci-lint (must be installed; config in .golangci.yaml)
make dockerx        # docker buildx bake --load

# Single package / single test
go test -v -race -count=1 -parallel=1 ./collector/... -run TestName
```

- Tests start embedded NATS servers and static HTTP fixture servers on **fixed ports** (`ClientPort=11224`, `MonitorPort=11424`, `StaticPort=11425` in `test/test.go`). Don't add `t.Parallel()`, and prefer `make test` over `go test ./...`, which runs packages concurrently on the same ports.
- golangci-lint enforces `gofmt` and `goimports`; run `go fmt ./...` before committing.

### Running the Exporter

```bash
./prometheus-nats-exporter -varz "http://localhost:8222"
./prometheus-nats-exporter -varz -connz -routez "http://localhost:8222"
./prometheus-nats-exporter -jsz all "http://localhost:8222"    # also enables varz, see below
# Serves http://0.0.0.0:7777/metrics by default (-port, -addr, -path)
```

- **Known bug in the "default to `-varz`" logic** (`updateOptions` in `main.go`): the `metricsSpecified` check includes `opts.GetJszFilter == ""`, which inverts it. With **no** metric flags, nothing is enabled and startup fails with `no Collectors specified`. With **only** `-jsz <value>`, varz is enabled too, and it prints a misleading `No metrics specified` message.
- **Server ID** (the `server_id` label), from the positional URL argument:
  - `http://host:8222` → ID is `scheme://host` (default)
  - `myid,http://host:8222` → explicit ID
  - single URL + `-use_internal_server_id` / `-use_internal_server_name` → fetched from `/varz`, retrying every `-ri` seconds (default 30) until the server answers
- Several URLs are accepted but print a warning; one exporter per server is the supported model.
- Scrape endpoint: HTTPS via `-tlscert`/`-tlskey`; basic auth via `-http_user`/`-http_pass` (plain text or a `$2a$` bcrypt hash; any other prefix, such as the `$2y$` that `htpasswd -B` writes, is compared as plain text). `-tlscacert` does **not** enable client cert verification: `generateTLSConfig` loads it into `ClientCAs` but hard-codes `ClientAuth: tls.NoClientCert`, so client certs are never requested.
- Logging: stderr by default; `-l` file, `-s` syslog, `-r` remote syslog; `-D`/`-V`/`-DV` for debug/trace.

## Architecture

**`main.go`** — flag parsing, server ID resolution, SIGINT/SIGTERM shutdown.

**`exporter/`** — `NATSExporter` owns the HTTP server and a private `prometheus.NewRegistry()` (not the global default registry), creates one collector per enabled endpoint, and validates the `-jsz` options. The package is also used as a Go library (`NewExporter`, `AddServer`, `Start`, `Stop`), so treat its exported identifiers as public API.

**`collector/`** — one file per endpoint; `NewCollector` in `collector.go` dispatches by endpoint name.

- **Reflection-based** (`NATSCollector` + `objectToMetrics` in `collector.go`), used only for `varz` and `subsz`:
  - Nested JSON is flattened into metric names (`jetstream.config.max_memory` → `jetstream_config_max_memory`), and numbers become gauges. Booleans, arrays and `skipFQN` entries are dropped.
  - String fields are dropped unless their key is in `labelKeys` (`server_id`, `server_name`, `version`, `domain`, `leader`, `name`, `start`, `config_load_time`). RFC3339 values become gauges holding Unix time in **milliseconds**; other allowed strings become a gauge set to 1 with a `value` label.
  - `skipFQN` drops a fixed set of flattened names (`leaf`, `trusted_operators_claim`, some `cluster_*`/`gateway_*` port, timeout and retry settings). Names are matched exactly, not by prefix, but an entry that is a JSON object (`leaf`) drops everything below it.
  - `mapKeys()` compares the response keys on every scrape. When they change, metrics for new fields are added, but none are removed: a field that disappears from the response keeps exporting its last value as long as polls succeed.
- **Hand-written** (`Describe`/`Collect` with explicit `prometheus.Desc`s): `connz`, `routez`, `gatewayz`, `leafz`, `accstatz`, `accountz`, `healthz`, `jsz`, `expvarz`, `ipqueuesz`. New server fields on these endpoints are **not** picked up automatically; add them explicitly. `jsz` is hand-written because its account→stream→consumer hierarchy needs typed labels with fixed cardinality.
- **`healthz.go` dual-metric pattern**: `healthz_status` is 0=ok / 1=not ok and is only emitted when the HTTP call succeeded; `healthz_status_value` is always emitted, with **inverted** polarity (1=ok) and a `value` label holding the server's status string or `unreachable`. Both are intentional; preserve them when modifying.
- Polling is synchronous inside `Collect()`: every Prometheus scrape makes live HTTP requests to NATS. When a server doesn't answer, no collector exports series for it, except `healthz_status_value`, which reports `unreachable`. (`varz`/`subsz` delete that server's series in `deleteServerSeries`.)
- Only `NATSCollector` (`varz`, `subsz`) locks its mutex. The hand-written collectors embed `sync.Mutex` but never lock it, and concurrent scrapes run their `Collect()` in parallel, so add locking before giving one of them mutable state.
- HTTP client: `NewExporter` takes `NATSExporterOptions.HTTPClient` (a client set after it is ignored). If it is nil, `NATSExporter.Start` builds a `collector.NewHTTPClient(nil)` (5s timeout per request, dial and TLS handshake, not configurable; proxy settings from the environment; its own keep-alive pool). The exporter passes the client to every collector with `collector.WithHTTPClient`. `main.go` builds one client, with the TLS config from the `-monitor_tls*` flags (`collector.NewTLSConfig`), and gives it to both the exporter and the server ID/name lookup. Without the option, `NewCollector`, `NewJszCollector` and `GetServer{ID,Name}FromVarz` each build their own. Don't hard-code a client in a collector or use `http.DefaultClient`.
- Metric types: reflection-based metrics are always gauges, even counter-like `varz` fields such as `in_msgs`. Hand-written collectors pick types per metric. Notably, in `connz`, `in_bytes`/`out_bytes`/`in_msgs`/`out_msgs` (per-connection and totals) are **counters**, and per-connection `start`/`last_activity`/`uptime` are untyped. Check the `prometheus.*Value` passed to `MustNewConstMetric` before assuming a type.

**`test/`** — test helpers: embedded NATS servers (`RunServer`, `RunJetStreamServerWithPorts`, …) and **static fixture servers** serving canned JSON from `test/data.go` (`RunJszStaticServer`, `RunGatewayzStaticServer`, `RunAccstatzStaticServer`, `RunLeafzStaticServer`, `RunRoutezStaticServer`, `RunExpvarzStaticServer`, `RunIpqueueszStaticServer`). For endpoints whose output is hard to produce from an embedded server, add a static fixture instead of coercing embedded NATS into the right shape.

### Metric naming

- Format: `<namespace>_<subsystem>_<name>`. Core endpoints use namespace `gnatsd` (kept for backward compatibility, not `nats`) and the endpoint as subsystem, e.g. `gnatsd_varz_connections`, `gnatsd_routez_route_rtt_seconds`.
- JetStream uses namespace `jetstream` and the hierarchy level as subsystem: `jetstream_{server,account,stream,consumer}_*`.
- `-prefix` replaces **both** namespaces. The `nats-io/k8s` Helm charts run with `-prefix nats`, so Helm users see `nats_varz_*` and `nats_stream_*` where binary users see `gnatsd_varz_*` and `jetstream_stream_*`. Evaluate any naming change against both; both dashboard variants live in `walkthrough/`.

### JetStream (`-jsz`)

`-jsz` takes a single, case-insensitive value: not a boolean and not a comma-separated list. Any other value fails startup, and an empty value disables JetStream collection.

| Value | Polls |
| --- | --- |
| `accounts` / `account` | `/jsz?accounts=true` |
| `streams` / `stream` | `/jsz?streams=true` |
| `consumers` / `consumer` / `all` | `/jsz?consumers=true&config=true&raft=true` |

Every value also polls `/varz`, for the `server_name` label. If that fails, no JetStream metrics are emitted, so a `/jsz` test fixture must serve `/varz` too. Only `consumers`/`all` fetch the stream config, so only they export `jetstream_stream_limit_*` and fill in the stream metadata labels below.

Stream/consumer metadata can be promoted to labels:

- `-jsz_stream_meta_keys "k1,k2"` → `stream_meta_<key>` labels on stream and consumer metrics. Known bug: with this flag, any stream that has a source or a mirror makes the whole scrape fail with HTTP 500, unless `-jsz accounts` is used (fixed by PR #462).
- `-jsz_consumer_meta_keys "k1,k2"` → `consumer_meta_<key>` labels on consumer metrics

## Release & distribution

- **Docker**: `natsio/prometheus-nats-exporter:{latest,version}` on Docker Hub (linux amd64, arm/v6, arm/v7, arm64), built via `docker-bake.hcl` + `.github/workflows/release.yaml`
- **Binaries**: GoReleaser (`.goreleaser.yml`) produces multi-arch builds — linux (amd64, arm/v6, arm/v7, arm64, 386, mips64le, s390x), macOS, Windows, FreeBSD
- **Packages**: Debian `.deb` via `nfpms` block in GoReleaser config
- **Downstream**: `nats-io/k8s` Helm charts embed this as a sidecar; changes to flags or metric names ripple to chart users
