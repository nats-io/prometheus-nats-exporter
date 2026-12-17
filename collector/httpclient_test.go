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
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewHTTPClient(t *testing.T) {
	hc := NewHTTPClient(nil)
	if hc == http.DefaultClient {
		t.Fatal("NewHTTPClient returned http.DefaultClient")
	}
	if hc.Timeout <= 0 || hc.Timeout >= 10*time.Second {
		t.Errorf("Timeout = %v, must be > 0 and stay below Prometheus' default 10s scrape_timeout", hc.Timeout)
	}
	tr, ok := hc.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T, want *http.Transport", hc.Transport)
	}
	if tr.Proxy == nil {
		t.Error("Proxy is nil: HTTP_PROXY, HTTPS_PROXY and NO_PROXY would be ignored")
	}
	// net/http finishes a dial in the background after the request gives
	// up, so only these limits stop a peer that stalls before answering.
	if tr.DialContext == nil {
		t.Error("DialContext is nil: dials would have no timeout")
	}
	if tr.TLSHandshakeTimeout <= 0 || tr.TLSHandshakeTimeout > hc.Timeout {
		t.Errorf("TLSHandshakeTimeout = %v, must be > 0 and at most the client Timeout %v",
			tr.TLSHandshakeTimeout, hc.Timeout)
	}
	if tr.IdleConnTimeout <= time.Minute {
		t.Errorf("IdleConnTimeout = %v, connections must outlive Prometheus' default 1m scrape interval to be reused",
			tr.IdleConnTimeout)
	}
	if tr.MaxIdleConnsPerHost < 12 {
		t.Errorf("MaxIdleConnsPerHost = %d, want >= 12: up to 12 collectors poll the same server at once",
			tr.MaxIdleConnsPerHost)
	}
	if NewHTTPClient(nil).Transport == hc.Transport {
		t.Error("two NewHTTPClient calls share a transport")
	}
}

func TestHTTPClientFrom(t *testing.T) {
	injected := &http.Client{}
	if got := httpClientFrom([]Option{WithHTTPClient(injected)}); got != injected {
		t.Fatal("httpClientFrom ignored the WithHTTPClient client")
	}

	cases := map[string][]Option{
		"no options": nil,
		"nil client": {WithHTTPClient(nil)},
		"nil option": {nil},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			got := httpClientFrom(opts)
			if got == http.DefaultClient || got.Timeout != defaultHTTPTimeout {
				t.Fatalf("got %+v, want a client from NewHTTPClient", got)
			}
		})
	}
}

// recordingTransport records the path of every request. With an empty body
// it fails every request, which collectors treat as an unreachable server,
// so nothing touches the network. Otherwise it answers 200 with body.
type recordingTransport struct {
	body  string
	mu    sync.Mutex
	paths []string
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.mu.Lock()
	rt.paths = append(rt.paths, req.URL.Path)
	rt.mu.Unlock()
	if rt.body == "" {
		return nil, errors.New("recordingTransport: request not sent")
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(rt.body)),
		Request:    req,
	}, nil
}

func (rt *recordingTransport) recorded() []string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return slices.Clone(rt.paths)
}

func TestCollectorsUseInjectedHTTPClient(t *testing.T) {
	cases := []struct {
		system, endpoint, wantPath string
	}{
		{CoreSystem, "varz", "/varz"},
		{CoreSystem, "subsz", "/subsz"},
		{CoreSystem, "connz", "/connz"},
		{CoreSystem, "connz_detailed", "/connz"},
		{CoreSystem, "healthz", "/healthz"},
		{CoreSystem, "healthz_js_enabled_only", "/healthz"},
		{CoreSystem, "healthz_js_server_only", "/healthz"},
		{CoreSystem, "gatewayz", "/gatewayz"},
		{CoreSystem, "accstatz", "/accstatz"},
		{CoreSystem, "accountz", "/accountz"},
		{CoreSystem, "leafz", "/leafz"},
		{CoreSystem, "routez", "/routez"},
		{CoreSystem, "expvarz", "/debug/vars"},
		{JetStreamSystem, "all", "/jsz"},
	}
	for _, tc := range cases {
		t.Run(tc.system+"_"+tc.endpoint, func(t *testing.T) {
			rt := &recordingTransport{}
			servers := []*CollectedServer{{ID: "id", URL: "http://nats.invalid:8222"}}
			coll := NewCollector(tc.system, tc.endpoint, "", servers,
				WithHTTPClient(&http.Client{Transport: rt}))
			if _, err := collectorSamples(coll, nil); err != nil {
				t.Fatal(err)
			}
			if got := rt.recorded(); !slices.Contains(got, tc.wantPath) {
				t.Fatalf("requests through the injected client = %v, want one to %s", got, tc.wantPath)
			}
		})
	}
}

func TestJszCollectorUsesInjectedHTTPClient(t *testing.T) {
	rt := &recordingTransport{}
	servers := []*CollectedServer{{ID: "id", URL: "http://nats.invalid:8222"}}
	coll := NewJszCollector("all", "", servers, nil, nil, WithHTTPClient(&http.Client{Transport: rt}))
	if _, err := collectorSamples(coll, nil); err != nil {
		t.Fatal(err)
	}
	if got := rt.recorded(); !slices.Contains(got, "/jsz") {
		t.Fatalf("requests through the injected client = %v, want one to /jsz", got)
	}
}

// A server that accepts the connection but never answers must not hang the
// scrape: the client times out and healthz reports the server unreachable.
func TestHealthzReportsUnreachableWhenServerHangs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // never answer; return once the client gives up
	}))
	t.Cleanup(srv.Close)

	hc := NewHTTPClient(nil)
	hc.Timeout = 200 * time.Millisecond
	servers := []*CollectedServer{{ID: "id", URL: srv.URL}}
	coll := NewCollector(CoreSystem, "healthz", "", servers, WithHTTPClient(hc))

	start := time.Now()
	samples, err := collectorSamples(coll, []string{"gnatsd_healthz_status", "gnatsd_healthz_status_value"})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Collect took %v; the client timeout did not bound it", elapsed)
	}
	if got := samples["gnatsd_healthz_status"]; len(got) != 0 {
		t.Fatalf("gnatsd_healthz_status emitted for an unreachable server: %v", got)
	}
	assertMetricSample(t, samples, "gnatsd_healthz_status_value", map[string]string{"value": "unreachable"}, 0)
}

// When a poll fails, varz must drop that server's series instead of
// repeating the values from its last successful poll, so a stuck server
// shows up as missing data rather than as a flat line.
func TestVarzDropsSeriesOfServerThatStopsAnswering(t *testing.T) {
	newServer := func(connections int) (*httptest.Server, *atomic.Bool) {
		var hang atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hang.Load() {
				<-r.Context().Done() // never answer; return once the client gives up
				return
			}
			_, _ = fmt.Fprintf(w, `{"connections":%d}`, connections)
		}))
		t.Cleanup(srv.Close)
		return srv, &hang
	}
	srvA, hangA := newServer(42)
	srvB, hangB := newServer(7)

	hc := NewHTTPClient(nil)
	hc.Timeout = 200 * time.Millisecond
	servers := []*CollectedServer{{ID: "a", URL: srvA.URL}, {ID: "b", URL: srvB.URL}}
	coll := NewCollector(CoreSystem, "varz", "", servers, WithHTTPClient(hc))

	connections := func() map[string]float64 {
		t.Helper()
		samples, err := collectorSamples(coll, []string{"gnatsd_varz_connections"})
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[string]float64)
		for _, sample := range samples["gnatsd_varz_connections"] {
			got[sample.labels["server_id"]] = sample.value
		}
		return got
	}

	if got, want := connections(), map[string]float64{"a": 42, "b": 7}; !maps.Equal(got, want) {
		t.Fatalf("both servers answer: connections = %v, want %v", got, want)
	}
	hangA.Store(true)
	if got, want := connections(), map[string]float64{"b": 7}; !maps.Equal(got, want) {
		t.Fatalf("server a hangs: connections = %v, want %v", got, want)
	}
	hangB.Store(true)
	if got := connections(); len(got) != 0 {
		t.Fatalf("both servers hang: connections = %v, want none", got)
	}
	hangA.Store(false)
	if got, want := connections(), map[string]float64{"a": 42}; !maps.Equal(got, want) {
		t.Fatalf("server a answers again: connections = %v, want %v", got, want)
	}
}

func TestServerIDLookupUsesInjectedHTTPClient(t *testing.T) {
	// The real server answers differently from the injected transport, so
	// ignoring WithHTTPClient fails the test instead of hanging it in the
	// lookup's retry loop.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"server_id":"NDEFAULTCLIENT","server_name":"default-client"}`)
	}))
	t.Cleanup(srv.Close)

	rt := &recordingTransport{body: `{"server_id":"NINJECTED","server_name":"injected"}`}
	hc := &http.Client{Transport: rt}

	if got := GetServerIDFromVarz(srv.URL, time.Second, WithHTTPClient(hc)); got != "NINJECTED" {
		t.Errorf("GetServerIDFromVarz = %q, want %q", got, "NINJECTED")
	}
	if got := GetServerNameFromVarz(srv.URL, time.Second, WithHTTPClient(hc)); got != "injected" {
		t.Errorf("GetServerNameFromVarz = %q, want %q", got, "injected")
	}
	if got, want := rt.recorded(), []string{"/varz", "/varz"}; !slices.Equal(got, want) {
		t.Errorf("requests through the injected client = %v, want %v", got, want)
	}
}
