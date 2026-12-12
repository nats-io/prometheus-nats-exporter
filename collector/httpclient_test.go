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
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPClient(t *testing.T) {
	hc := NewHTTPClient()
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
	if tr.IdleConnTimeout <= time.Minute {
		t.Errorf("IdleConnTimeout = %v, connections must outlive Prometheus' default 1m scrape interval to be reused",
			tr.IdleConnTimeout)
	}
	if tr.MaxIdleConnsPerHost < 12 {
		t.Errorf("MaxIdleConnsPerHost = %d, want >= 12: up to 12 collectors poll the same server at once",
			tr.MaxIdleConnsPerHost)
	}
	if NewHTTPClient().Transport == hc.Transport {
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
