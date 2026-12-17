// Copyright 2026 The NATS Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package collector

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

const (
	// defaultHTTPTimeout bounds each request to the NATS monitoring
	// endpoint. Prometheus runs collectors in parallel and waits for all of
	// them, and its default scrape_timeout is 10s, so one request that never
	// returns would fail the whole scrape. The limit is per request, not per
	// collector: jsz makes two requests in a row and accountz one per
	// account, so a server that stalls part-way through can hold them longer.
	//
	// It is also the dial and TLS handshake timeout. net/http finishes a
	// dial in the background after the request gives up, so without them a
	// peer that stalls before answering would keep one more socket open per
	// collector on every scrape.
	defaultHTTPTimeout = 5 * time.Second

	// idleConnTimeout closes pooled connections that nobody reused.
	// nats-server never closes idle monitoring connections itself, so this
	// is the only cleanup. It is longer than Prometheus' default 1m scrape
	// interval, so connections are reused from one scrape to the next.
	idleConnTimeout = 90 * time.Second

	// maxIdleConnsPerHost keeps an idle connection for each collector, since
	// on every scrape they all poll the same server at once: up to 12 today
	// (the three healthz variants count separately; connz and connz_detailed
	// are mutually exclusive), plus headroom. Raise it if a collector is
	// added and it no longer covers them.
	maxIdleConnsPerHost = 16
)

// NewHTTPClient returns a client for polling a NATS server monitoring
// endpoint: a 5s timeout per request, dial and TLS handshake, proxy
// settings from the environment (HTTP_PROXY, HTTPS_PROXY, NO_PROXY) and a
// keep-alive connection pool of its own. Share one client between the
// collectors of an exporter.
//
// tlsConfig configures connections to https URLs, for example to trust a
// private CA or to present a client certificate (see NewTLSConfig). With
// nil, the system roots are used. The client keeps a copy, so changing
// tlsConfig afterwards has no effect.
func NewHTTPClient(tlsConfig *tls.Config) *http.Client {
	return &http.Client{
		Timeout: defaultHTTPTimeout,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: defaultHTTPTimeout}).DialContext,
			TLSClientConfig:     tlsConfig.Clone(), // nil stays nil
			TLSHandshakeTimeout: defaultHTTPTimeout,
			IdleConnTimeout:     idleConnTimeout,
			MaxIdleConnsPerHost: maxIdleConnsPerHost,
		},
	}
}

// Option configures NewCollector, NewJszCollector, GetServerIDFromVarz and
// GetServerNameFromVarz.
type Option func(*options)

type options struct {
	httpClient *http.Client
}

// WithHTTPClient sets the client used to poll the NATS server monitoring
// endpoint. Without it, or with a nil client, each call builds its own
// client with NewHTTPClient.
func WithHTTPClient(hc *http.Client) Option {
	return func(o *options) {
		o.httpClient = hc
	}
}

// httpClientFrom returns the client set by WithHTTPClient, or a new client
// from NewHTTPClient when there is none.
func httpClientFrom(opts []Option) *http.Client {
	var o options
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	if o.httpClient == nil {
		return NewHTTPClient(nil)
	}
	return o.httpClient
}
