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
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	pet "github.com/nats-io/prometheus-nats-exporter/test"
	"github.com/prometheus/client_golang/prometheus"
)

// The negative cases below assume that the system trust store does not trust
// the repo's private test CA.

// tlsMonitor is an https server, using the test server certificate, that
// records the path of each request it served. A request only reaches the
// handler after a successful TLS handshake.
type tlsMonitor struct {
	*httptest.Server
	mu    sync.Mutex
	paths []string
}

func startTLSMonitor(t *testing.T, clientAuth tls.ClientAuthType) *tlsMonitor {
	t.Helper()
	cert, err := tls.LoadX509KeyPair(pet.ServerCertFile, pet.ServerKeyFile)
	if err != nil {
		t.Fatalf("loading server certificate: %v", err)
	}
	m := &tlsMonitor{}
	m.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.paths = append(m.paths, r.URL.Path)
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"server_id":"TLS_SERVER_ID"}`)
	}))
	m.TLS = &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   clientAuth,
		ClientCAs:    caOnlyTLSConfig(t).RootCAs,
		MinVersion:   tls.VersionTLS12,
	}
	// Failed handshakes are expected in the negative cases.
	m.Config.ErrorLog = log.New(io.Discard, "", 0)
	m.StartTLS()
	t.Cleanup(m.Close)
	return m
}

func (m *tlsMonitor) served() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.paths)
}

// caOnlyTLSConfig trusts the test CA and presents no client certificate.
func caOnlyTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	cfg, err := NewTLSConfig(pet.CACertFile, "", "")
	if err != nil {
		t.Fatalf("building the TLS config: %v", err)
	}
	return cfg
}

func getURL(hc *http.Client, url string) error {
	resp, err := hc.Get(url)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

func TestNewHTTPClientUsesTLSConfig(t *testing.T) {
	m := startTLSMonitor(t, tls.NoClientCert)

	err := getURL(NewHTTPClient(nil), m.URL+"/varz")
	if err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("expected a certificate error without the test CA, got %v", err)
	}
	if got := m.served(); len(got) != 0 {
		t.Fatalf("served %v without the test CA", got)
	}

	if err := getURL(NewHTTPClient(caOnlyTLSConfig(t)), m.URL+"/varz"); err != nil {
		t.Fatalf("request with the test CA failed: %v", err)
	}
	if got := m.served(); !slices.Equal(got, []string{"/varz"}) {
		t.Fatalf("served %v, want [/varz]", got)
	}
}

// writeOtherCA writes a freshly generated CA certificate, unrelated to the
// repo's test CA, and returns its path.
func writeOtherCA(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "other test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "other-ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewHTTPClientRejectsOtherCA(t *testing.T) {
	m := startTLSMonitor(t, tls.NoClientCert)
	cfg, err := NewTLSConfig(writeOtherCA(t), "", "")
	if err != nil {
		t.Fatal(err)
	}
	err = getURL(NewHTTPClient(cfg), m.URL+"/varz")
	if err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("expected a certificate error with an unrelated CA, got %v", err)
	}
	if got := m.served(); len(got) != 0 {
		t.Fatalf("served %v with an unrelated CA", got)
	}
}

func TestNewHTTPClientVerifiesHostname(t *testing.T) {
	m := startTLSMonitor(t, tls.NoClientCert)
	hc := NewHTTPClient(caOnlyTLSConfig(t))
	tr := hc.Transport.(*http.Transport)
	tr.Proxy = nil // HTTPS_PROXY would otherwise get the request for this name
	// Reach the test server under a name its certificate doesn't carry.
	addr := m.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	err := getURL(hc, "https://not-in-the-san.invalid/varz")
	var hostErr x509.HostnameError
	if !errors.As(err, &hostErr) {
		t.Fatalf("expected a hostname mismatch error, got %v", err)
	}
	if got := m.served(); len(got) != 0 {
		t.Fatalf("served %v under a name the certificate doesn't carry", got)
	}
}

func TestNewHTTPClientPresentsClientCertificate(t *testing.T) {
	m := startTLSMonitor(t, tls.RequireAndVerifyClientCert)

	if err := getURL(NewHTTPClient(caOnlyTLSConfig(t)), m.URL+"/varz"); err == nil {
		t.Fatal("the server requires a client certificate, but a request without one succeeded")
	}

	cfg, err := NewTLSConfig(pet.CACertFile, pet.ClientCertFile, pet.ClientKeyFile)
	if err != nil {
		t.Fatalf("building the TLS config: %v", err)
	}
	if err := getURL(NewHTTPClient(cfg), m.URL+"/varz"); err != nil {
		t.Fatalf("request with a client certificate failed: %v", err)
	}
	if got := m.served(); !slices.Equal(got, []string{"/varz"}) {
		t.Fatalf("served %v, want [/varz]", got)
	}
}

func TestNewHTTPClientCopiesTLSConfig(t *testing.T) {
	m := startTLSMonitor(t, tls.NoClientCert)
	cfg := caOnlyTLSConfig(t)
	hc := NewHTTPClient(cfg)
	if hc.Transport.(*http.Transport).TLSClientConfig == cfg {
		t.Fatal("the client uses the caller's TLS config instead of a copy")
	}

	// Changing the caller's config afterwards has no effect on the client.
	cfg.RootCAs = nil
	if err := getURL(hc, m.URL+"/varz"); err != nil {
		t.Fatalf("request failed after the caller changed its TLS config: %v", err)
	}
	// And using the client doesn't change the caller's config.
	if cfg.NextProtos != nil {
		t.Fatalf("the caller's TLS config was modified: NextProtos = %v", cfg.NextProtos)
	}
}

// collectMetric runs Collect on coll once and returns the samples of metric.
func collectMetric(t *testing.T, coll prometheus.Collector, metric string) []metricSample {
	t.Helper()
	samples, err := collectorSamples(coll, []string{metric})
	if err != nil {
		t.Fatal(err)
	}
	return samples[metric]
}

func TestCollectorsOverHTTPS(t *testing.T) {
	s := pet.RunHTTPSServer()
	defer s.Shutdown()
	// A client connection makes per-connection and per-account metrics appear.
	nc := pet.CreateClientConnSubscribeAndPublish(t)
	defer nc.Close()

	servers := []*CollectedServer{{ID: "id", URL: fmt.Sprintf("https://127.0.0.1:%d", pet.MonitorPort)}}
	withCA := WithHTTPClient(NewHTTPClient(caOnlyTLSConfig(t)))
	withoutCA := WithHTTPClient(NewHTTPClient(nil))

	// A metric each collector emits against a bare nats-server. gatewayz
	// emits nothing without gateways, so it isn't listed.
	tests := []struct{ system, endpoint, metric string }{
		{CoreSystem, "varz", "gnatsd_varz_connections"},
		{CoreSystem, "subsz", "gnatsd_subsz_num_subscriptions"},
		{CoreSystem, "connz", "gnatsd_connz_num_connections"},
		{CoreSystem, "connz_detailed", "gnatsd_connz_last_activity"},
		{CoreSystem, "healthz", "gnatsd_healthz_status"},
		{CoreSystem, "healthz_js_enabled_only", "gnatsd_healthz_js_enabled_only_status"},
		{CoreSystem, "healthz_js_server_only", "gnatsd_healthz_js_server_only_status"},
		{CoreSystem, "routez", "gnatsd_routez_num_routes"},
		{CoreSystem, "leafz", "gnatsd_leafz_conn_nodes_total"},
		{CoreSystem, "accstatz", "gnatsd_accstatz_current_connections"},
		{CoreSystem, "accountz", "gnatsd_accountz_client_connections"},
		{JetStreamSystem, "all", "jetstream_server_jetstream_disabled"},
	}
	for _, tc := range tests {
		t.Run(tc.system+"_"+tc.endpoint, func(t *testing.T) {
			without := NewCollector(tc.system, tc.endpoint, "", servers, withoutCA)
			if got := collectMetric(t, without, tc.metric); len(got) != 0 {
				t.Fatalf("%s emitted without the CA: %v", tc.metric, got)
			}
			with := NewCollector(tc.system, tc.endpoint, "", servers, withCA)
			if got := collectMetric(t, with, tc.metric); len(got) == 0 {
				t.Fatalf("%s missing over https with the CA", tc.metric)
			}
		})
	}
}

func TestHealthzOverHTTPSReportsOK(t *testing.T) {
	s := pet.RunHTTPSServer()
	defer s.Shutdown()

	servers := []*CollectedServer{{ID: "id", URL: fmt.Sprintf("https://127.0.0.1:%d", pet.MonitorPort)}}
	coll := NewCollector(CoreSystem, "healthz", "", servers, WithHTTPClient(NewHTTPClient(caOnlyTLSConfig(t))))
	samples, err := collectorSamples(coll, []string{"gnatsd_healthz_status", "gnatsd_healthz_status_value"})
	if err != nil {
		t.Fatal(err)
	}
	// gnatsd_healthz_status is only emitted after a successful scrape; 0 means ok.
	assertMetricSample(t, samples, "gnatsd_healthz_status", map[string]string{"server_id": "id"}, 0)
	assertMetricSample(t, samples, "gnatsd_healthz_status_value", map[string]string{"value": "ok"}, 1)
}
