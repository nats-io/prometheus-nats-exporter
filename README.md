[![License][License-Image]][License-Url] ![Build][Build-Status-Image] [![Coverage][Coverage-Image]][Coverage-Url]

# The Prometheus NATS Exporter

The Prometheus NATS Exporter consists of both a package and an application that
exports [NATS server](https://docs.nats.io/nats-concepts/overview) metrics
to [Prometheus](https://prometheus.io/) for monitoring.  
The exporter aggregates metrics from the NATS server server [monitoring endpoints](https://docs.nats.io/running-a-nats-service/nats_admin/monitoring#monitoring-endpoints) you choose (varz, connz, subz,
routez, healthz...) into a single Prometheus exporter endpoint.

For an alternative approach that uses a System account instead of HTTP monitoring endpoints, see also: [NATS Surveyor](https://github.com/nats-io/nats-surveyor)

# Build

``` bash
make build
```

If you want to run tests, you can do this.

```bash
make test
make lint

# If you want to see the coverage locally, then run this.
# make test-cover
```

# Run

Start the prometheus-nats-exporter executable, and poll the `varz` metrics
endpoints of the NATS server located on `localhost` configured with a monitor
port of `5555`.

``` bash
prometheus-nats-exporter -varz "http://localhost:5555"
```

To run with docker, you can use the following image:

```sh
docker run natsio/prometheus-nats-exporter:latest
```

## Usage

With multiple monitoring URLs, `-use_internal_server_id` or `-use_internal_server_name`
looks up each untagged server in its own `/varz` endpoint before the exporter starts.
An explicit `tag,url` keeps its tag. If both flags are set, the ID takes precedence.

```bash
prometheus-nats-exporter <flags> url
# ./prometheus-nats-exporter
Usage:  ./prometheus-nats-exporter <flags> url
  -D    Enable debug log level.
  -DV
        Enable debug and trace log levels.
  -V    Enable trace log level.
  -a string
        Network host to listen on. (default "0.0.0.0")
  -accountz
        Get accountz metrics and limits.      
  -accstatz
        Get accstatz metrics.
  -addr string
        Network host to listen on. (default "0.0.0.0")
  -connz
        Get connection metrics.
  -connz_detailed connz
        Get detailed connection metrics for each client. Enables flag connz implicitly.
  -expvarz
        Get the server's Go runtime memory and GC metrics from /debug/vars.
  -gatewayz
        Get gateway metrics.
  -healthz
        Get health metrics.
  -healthz_js_enabled_only
        Get health metrics with js-enabled-only=true.
  -healthz_js_server_only
        Get health metrics with js-server-only=true.
  -http_pass string
        Set the password for HTTP scrapes. NATS bcrypt supported.
  -http_user string
        Enable basic auth and set user name for HTTP scrapes.
  -ipqueuesz
        Get internal queue metrics.
  -ipqueuesz_all
        Also report internal queues that are empty, as zeros (passes all=1). Can be expensive without -ipqueuesz_filter. Requires -ipqueuesz.
  -ipqueuesz_filter string
        Only report internal queues whose name contains this string (e.g. " messages"). Requires -ipqueuesz.
  -jsz string
        Select JetStream metrics to filter (e.g streams, accounts, consumers)
  -jsz_stream_meta_keys
        Select JetStream stream metadata to output (comma separated)
  -jsz_consumer_meta_keys
        Select JetStream consumer metadata to output (comma separated)
  -l string
        Log file name.
  -leafz
        Get leaf metrics.
  -log string
        Log file name.
  -monitor_tlscacert string
        CA bundle to verify the NATS server monitoring endpoint (https URLs). Replaces the system roots.
  -monitor_tlscert string
        Client certificate to present to the NATS server monitoring endpoint (https URLs).
  -monitor_tlskey string
        Private key for -monitor_tlscert.
  -p int
        Port to listen on. (default 7777)
  -path string
        URL path from which to serve scrapes. (default "/metrics")
  -port int
        Port to listen on. (default 7777)
  -prefix string
        Replace the default prefix for all the metrics.
  -r string
        Remote syslog address to write log statements.
  -remote_syslog string
        Write log statements to a remote syslog.
  -ri int
        Interval in seconds to retry NATS Server monitor URL. (default 30)
  -routez
        Get route metrics.
  -s    Write log statements to the syslog.
  -subz
        Get subscription metrics.
  -syslog
        Write log statements to the syslog.
  -tlscacert string
        Client certificate CA for verification (used with HTTPS).
  -tlscert string
        Server certificate file (Enables HTTPS).
  -tlskey string
        Private key for server certificate (used with HTTPS).
  -use_internal_server_id
        Enables using ServerID from /varz
  -use_internal_server_name
        Enables using ServerName from /varz
  -varz
        Get general metrics.
  -version
        Show exporter version and exit.

```

### The URL parameter

The url parameter is a standard url.  Both `http` and `https` (when TLS is
configured) is supported.

e.g.
`http://denver1.foobar.com:8222`

When the monitoring endpoint uses `https` with a certificate from a private CA,
pass that CA with `-monitor_tlscacert`. It replaces the system roots for the
monitoring connection, and the host in the url must match a name in the server
certificate. `-monitor_tlscert` and `-monitor_tlskey` add a client certificate,
which is only needed when the endpoint requires one: behind an mTLS proxy, or
when nats-server has OCSP peer verification (`ocsp_peer`) enabled on its client
TLS block. These flags don't affect `-tlscert`, `-tlskey` and `-tlscacert`,
which configure the exporter's own `/metrics` listener.

e.g.
`prometheus-nats-exporter -varz -monitor_tlscacert /etc/nats/ca.pem https://nats.example.com:8222`

### Route metrics

Enable `-routez` to export one series for each route connection. Metric names use
the configured prefix: `gnatsd` by default and commonly `nats` in Helm deployments.

| Metric suffix | Source | Description |
| --- | --- | --- |
| `routez_num_routes` | `num_routes` | Total route connections for the server. |
| `routez_route_info` | constant `1` | Route metadata, including `is_configured`, `did_solicit`, and `compression` labels. |
| `routez_route_pending_bytes` | `pending_size` | Bytes waiting to be written to the route. |
| `routez_route_rtt_seconds` | `rtt` | Route round-trip time in seconds. |
| `routez_route_in_msgs` | `in_msgs` | Messages received over the route. |
| `routez_route_out_msgs` | `out_msgs` | Messages sent over the route. |
| `routez_route_in_bytes` | `in_bytes` | Bytes received over the route. |
| `routez_route_out_bytes` | `out_bytes` | Bytes sent over the route. |
| `routez_route_subscriptions` | `subscriptions` | Subscriptions propagated over the route. |
| `routez_route_uptime_seconds` | `uptime` | Route uptime in seconds. |
| `routez_route_idle_seconds` | `idle` | Route idle time in seconds. |
| `routez_route_start_time_seconds` | `start` | Route start time as Unix seconds. |
| `routez_route_last_activity_seconds` | `last_activity` | Last route activity as Unix seconds. |

`routez_route_pending_bytes` should normally remain near zero; sustained or
spiky values can indicate head-of-line blocking on that route. The `rid` label
distinguishes pooled connections to the same peer, while `account` identifies
dedicated pinned-account routes.

### Go runtime metrics

Enable `-expvarz` to export the server's own Go memory and garbage collector
statistics (`runtime.MemStats`), read from `/debug/vars` on the monitoring port.
The exporter's `go_*` metrics describe the exporter process, not the server.
Metric names use the configured prefix: `gnatsd` by default and commonly `nats`
in Helm deployments.

| Metric suffix | Type | Source | Description |
| --- | --- | --- | --- |
| `expvarz_memstats_gc_cycles_total` | counter | `NumGC` | Completed GC cycles. |
| `expvarz_memstats_forced_gc_cycles_total` | counter | `NumForcedGC` | GC cycles forced by a `runtime.GC` call. |
| `expvarz_memstats_gc_pause_seconds_total` | counter | `PauseTotalNs` | Time spent in stop-the-world GC pauses. |
| `expvarz_memstats_alloc_bytes_total` | counter | `TotalAlloc` | Bytes allocated for heap objects. |
| `expvarz_memstats_heap_alloc_bytes` | gauge | `HeapAlloc` | Bytes of allocated heap objects. |
| `expvarz_memstats_heap_objects` | gauge | `HeapObjects` | Allocated heap objects. |
| `expvarz_memstats_heap_inuse_bytes` | gauge | `HeapInuse` | Bytes in in-use heap spans. |
| `expvarz_memstats_heap_released_bytes` | gauge | `HeapReleased` | Heap bytes returned to the OS. |
| `expvarz_memstats_next_gc_bytes` | gauge | `NextGC` | Target heap size of the next GC cycle. |
| `expvarz_memstats_sys_bytes` | gauge | `Sys` | Bytes of memory obtained from the OS. |
| `expvarz_memstats_last_gc_time_seconds` | gauge | `LastGC` | End of the last GC cycle as Unix seconds. |
| `expvarz_memstats_gc_cpu_fraction` | gauge | `GCCPUFraction` | Fraction of CPU time used by the GC since the server started. |

`gc_cpu_fraction` is a lifetime average, so it reacts slowly. For current GC
activity use `rate()` of `gc_cycles_total` (collections per second) and of
`gc_pause_seconds_total` (fraction of time in stop-the-world pauses).
`GOMEMLIMIT` is enforced against `Sys - HeapReleased`, so compare the limit
with `sys_bytes - heap_released_bytes`.

# Monitoring

The NATS Prometheus exporter exposes metrics through an HTTP interface, and will
default to:
`http://0.0.0.0:7777/metrics`.

When `--http_user` and `--http_pass` is used, you will need to set the username
password in prometheus.  See `basic_auth` in the prometheus configuration
documentation.  If using a bcrypted password use **a very low cost** as scrapes
occur frequently.

It will return output that is readable by Prometheus.

The returned data looks like this:

```text
# HELP gnatsd_varz_in_bytes in_bytes
# TYPE gnatsd_varz_in_bytes gauge
gnatsd_varz_in_bytes{server_id="http://localhost:8222"} 0
# HELP gnatsd_varz_in_msgs in_msgs
# TYPE gnatsd_varz_in_msgs gauge
gnatsd_varz_in_msgs{server_id="http://localhost:8222"} 0
# HELP gnatsd_varz_max_connections max_connections
# TYPE gnatsd_varz_max_connections gauge
gnatsd_varz_max_connections{server_id="http://localhost:8222"} 65536
```

## Internal queue metrics

Enable `-ipqueuesz` to collect internal queue sizes from the NATS server's
`/ipqueuesz` endpoint. To select queues by a case-sensitive substring of their
name, also set `-ipqueuesz_filter`:

```bash
prometheus-nats-exporter -ipqueuesz -ipqueuesz_filter " messages" "http://localhost:8222"
```

This example selects stream message queues. Without a filter, all non-empty
internal queues are reported. The collector exposes two gauges, each labeled
with `server_id` and `queue` (the queue name):

| Metric | Description |
| --- | --- |
| `gnatsd_ipqueuesz_pending` | Items waiting in the queue. |
| `gnatsd_ipqueuesz_in_progress` | Items taken from the queue and still being processed. |

`-prefix` replaces `gnatsd`, so `-prefix nats` produces
`nats_ipqueuesz_pending` and `nats_ipqueuesz_in_progress`.

The `queue` label carries account, stream, consumer and RAFT group names.
Without a filter, cardinality follows the number of busy streams, consumers and
RAFT groups.

By default the server omits empty queues, so their series disappear instead of
reporting zero. That is fine for `pending > N` alerts. It is bad for graphs and
`avg_over_time`, and a missing series looks the same as a failed scrape. Set
`-ipqueuesz_all` to report empty queues as zeros.

For dashboards, collect one stable series per stream:

```bash
prometheus-nats-exporter -ipqueuesz -ipqueuesz_all -ipqueuesz_filter " messages" "http://localhost:8222"
```

The stream ingest queue is named `[ACC:<account>] stream '<name>' messages`.
Do not set `-ipqueuesz_all` without a filter unless you want every internal
queue on the server.

Requests to the NATS endpoint time out after five seconds. A failed request
produces no queue samples for that server.

# The NATS Prometheus Exporter API

The NATS prometheus exporter also provides a simple and easy to use API that
allows it to run embedded in your code.

## Import the exporter package

```go
    // import the API like this
    import (
      "github.com/nats-io/prometheus-nats-exporter/exporter"
    )
```

## API Usage

In just a few lines of code, configure and launch an instance of the exporter.

```go
 // Get the default options, and set what you need to.  The listen address and port
 // is how prometheus can poll for collected data.
 opts := exporter.GetDefaultExporterOptions()
 opts.ListenAddress = "localhost"
 opts.ListenPort = 8888
 opts.GetVarz = true
 opts.NATSServerURL = "http://localhost:8222"

 // create an exporter instance, ready to be launched.
 exp := exporter.NewExporter(opts)

 // start collecting data
 exp.Start()

 // when done, simply call Stop()
 exp.Stop()

 // For convenience, you can block until the exporter is stopped
 exp.WaitUntilDone()
```

To poll an `https` monitoring endpoint whose certificate comes from a private
CA, give the exporter an HTTP client that trusts that CA. This is what the
`-monitor_tls*` flags do. Set it before calling `exporter.NewExporter`, which
takes the client from the options and ignores one set later. The snippet also
needs `github.com/nats-io/prometheus-nats-exporter/collector` in the imports.

```go
 tlsConfig, err := collector.NewTLSConfig("/etc/nats/ca.pem", "", "")
 if err != nil {
  // handle the error
 }
 opts.HTTPClient = collector.NewHTTPClient(tlsConfig)
 exp := exporter.NewExporter(opts)
```

# Monitoring Walkthrough

For additional information, refer to the [walkthrough](walkthrough/README.md) of
monitoring NATS with Prometheus and Grafana.

[License-Url]: https://www.apache.org/licenses/LICENSE-2.0
[License-Image]: https://img.shields.io/badge/License-Apache2-blue.svg
[Build-Status-Image]: https://img.shields.io/github/actions/workflow/status/nats-io/prometheus-nats-exporter/coverage.yaml?branch=main
[Coverage-Url]: https://coveralls.io/github/nats-io/prometheus-nats-exporter?branch=main
[Coverage-Image]: https://coveralls.io/repos/github/nats-io/prometheus-nats-exporter/badge.svg?branch=main
