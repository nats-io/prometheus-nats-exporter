// Copyright 2017-2018 The NATS Authors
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

package test

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestCreateClientConnSubscribeAndPublish(t *testing.T) {
	s := RunServer()
	defer s.Shutdown()

	CreateClientConnSubscribeAndPublish(t).Close()
}

func TestRunHTTPSServer(t *testing.T) {
	s := RunHTTPSServer()
	defer s.Shutdown()

	// Plain NATS clients still connect, so existing helpers keep working.
	CreateClientConnSubscribeAndPublish(t).Close()

	pem, err := os.ReadFile(CACertFile)
	if err != nil {
		t.Fatalf("reading CA file: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("no certificates in CA file")
	}
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}
	resp, err := client.Get(fmt.Sprintf("https://127.0.0.1:%d/healthz", MonitorPort))
	if err != nil {
		t.Fatalf("https healthz: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading healthz body: %v", err)
	}
	if !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("unexpected healthz body: %s", body)
	}
}
