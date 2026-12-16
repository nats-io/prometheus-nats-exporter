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

package exporter

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	pet "github.com/nats-io/prometheus-nats-exporter/test"
)

// recordingRoundTripper records the path of every request and passes it on.
type recordingRoundTripper struct {
	next  http.RoundTripper
	mu    sync.Mutex
	paths []string
}

func (rt *recordingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.mu.Lock()
	rt.paths = append(rt.paths, req.URL.Path)
	rt.mu.Unlock()
	return rt.next.RoundTrip(req)
}

func (rt *recordingRoundTripper) recorded() []string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return slices.Clone(rt.paths)
}

func TestExporterPollsThroughItsHTTPClient(t *testing.T) {
	opts := getDefaultExporterTestOptions()
	opts.ListenAddress = "localhost"
	opts.ListenPort = 0
	opts.GetVarz = true
	opts.GetConnz = true
	opts.GetHealthz = true
	opts.GetJszFilter = "streams"

	s := pet.RunServer()
	defer s.Shutdown()

	rt := &recordingRoundTripper{next: &http.Transport{}}
	opts.HTTPClient = &http.Client{Transport: rt}
	exp := NewExporter(opts)
	if err := exp.Start(); err != nil {
		t.Fatalf("%v", err)
	}
	defer exp.Stop()

	if err := checkExporter(exp.addr, false); err != nil {
		t.Fatalf("%v", err)
	}
	got := rt.recorded()
	for _, want := range []string{"/varz", "/connz", "/healthz", "/jsz"} {
		if !slices.Contains(got, want) {
			t.Errorf("no request to %s through the exporter's client; requests: %v", want, got)
		}
	}
}

func TestExporterKeepsHTTPClientAcrossRestart(t *testing.T) {
	opts := getDefaultExporterTestOptions()
	opts.ListenAddress = "localhost"
	opts.ListenPort = 0
	opts.GetVarz = true

	s := pet.RunServer()
	defer s.Shutdown()

	exp := NewExporter(opts)
	if err := exp.Start(); err != nil {
		t.Fatalf("%v", err)
	}
	first := exp.httpClient
	if first == nil || first.Timeout <= 0 {
		t.Fatal("Start did not create an HTTP client with a timeout")
	}
	exp.Stop()

	if err := exp.Start(); err != nil {
		t.Fatalf("%v", err)
	}
	defer exp.Stop()
	if exp.httpClient != first {
		t.Fatal("restarting the exporter replaced its HTTP client")
	}
}
