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
	"crypto/x509"
	"os"
	"strings"
	"testing"

	pet "github.com/nats-io/prometheus-nats-exporter/test"
)

func TestNewTLSConfigUnset(t *testing.T) {
	cfg, err := NewTLSConfig("", "", "")
	if err != nil || cfg != nil {
		t.Fatalf("expected no config and no error, got %v, %v", cfg, err)
	}
}

func TestNewTLSConfig(t *testing.T) {
	tests := []struct {
		name          string
		ca, cert, key string
		wantRoots     bool
		wantCerts     int
	}{
		{name: "ca only", ca: pet.CACertFile, wantRoots: true},
		{name: "client cert only", cert: pet.ClientCertFile, key: pet.ClientKeyFile, wantCerts: 1},
		{
			name: "ca and client cert",
			ca:   pet.CACertFile, cert: pet.ClientCertFile, key: pet.ClientKeyFile,
			wantRoots: true, wantCerts: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := NewTLSConfig(tc.ca, tc.cert, tc.key)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.MinVersion != tls.VersionTLS12 {
				t.Fatalf("expected TLS 1.2 minimum, got %x", cfg.MinVersion)
			}
			if (cfg.RootCAs != nil) != tc.wantRoots {
				t.Fatalf("RootCAs set = %v, want %v", cfg.RootCAs != nil, tc.wantRoots)
			}
			if len(cfg.Certificates) != tc.wantCerts {
				t.Fatalf("got %d certificates, want %d", len(cfg.Certificates), tc.wantCerts)
			}
		})
	}
}

func TestNewTLSConfigReplacesSystemRoots(t *testing.T) {
	cfg, err := NewTLSConfig(pet.CACertFile, "", "")
	if err != nil {
		t.Fatal(err)
	}
	pemBytes, err := os.ReadFile(pet.CACertFile)
	if err != nil {
		t.Fatal(err)
	}
	want := x509.NewCertPool()
	want.AppendCertsFromPEM(pemBytes)
	if !cfg.RootCAs.Equal(want) {
		t.Fatal("RootCAs is not exactly the CA file: the system roots are not replaced")
	}
}

func TestNewTLSConfigInvalid(t *testing.T) {
	tests := []struct {
		name          string
		ca, cert, key string
		wantErr       string
	}{
		{name: "missing ca file", ca: "garbage", wantErr: "failed to read the CA file"},
		{name: "ca file without certificates", ca: pet.ServerKeyFile, wantErr: "no certificates found"},
		{name: "cert without key", ca: pet.CACertFile, cert: pet.ClientCertFile, wantErr: "without a key"},
		{name: "key without cert", ca: pet.CACertFile, key: pet.ClientKeyFile, wantErr: "without a certificate"},
		{name: "missing cert file", cert: "garbage", key: pet.ClientKeyFile, wantErr: "certificate/key pair"},
		{name: "mismatched pair", cert: pet.ClientCertFile, key: pet.ServerKeyFile, wantErr: "certificate/key pair"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := NewTLSConfig(tc.ca, tc.cert, tc.key)
			if err == nil {
				t.Fatalf("expected an error, got config %v", cfg)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}
