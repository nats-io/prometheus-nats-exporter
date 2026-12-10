// Copyright 2017-2023 The NATS Authors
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

// Package test can be used to create NATS servers used in exporter and
// collector tests.
package test

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/logger"
	"github.com/nats-io/nats-server/v2/server"
	natsserver "github.com/nats-io/nats-server/v2/test"
	"github.com/nats-io/nats.go"
)

const (
	clientCert = "../test/certs/client.pem"
	clientKey  = "../test/certs/client.key"
	serverCert = "../test/certs/server.pem"
	serverKey  = "../test/certs/server.key"
	caCert     = "../test/certs/ca.pem"
)

// ClientPort is the default port for clients to connect
const ClientPort = 11224

// MonitorPort is the default monitor port
const MonitorPort = 11424

// StaticPort is where static nats metrics are served
const StaticPort = 11425

// RunServer runs the NATS server in a go routine
func RunServer() *server.Server {
	return RunServerWithPorts(ClientPort, MonitorPort)
}

// RunHTTPSServer runs a secure NATS server
func RunHTTPSServer() *server.Server {
	resetPreviousHTTPConnections()
	tlsConfig := &tls.Config{}

	caCertValue, err := os.ReadFile(caCert)
	if err != nil {
		log.Fatalf("Got error reading RootCA file: %s", err)
	}
	caCertPool := x509.NewCertPool()
	caCertPool.AppendCertsFromPEM(caCertValue)
	tlsConfig.RootCAs = caCertPool

	cert, err := tls.LoadX509KeyPair(serverCert, serverKey)
	if err != nil {
		log.Fatalf("Got error reading client certificates: %s", err)
	}
	tlsConfig.Certificates = []tls.Certificate{cert}

	opts := &server.Options{
		ServerName:  "",
		Host:        "127.0.0.1",
		Port:        ClientPort,
		HTTPHost:    "127.0.0.1",
		HTTPSPort:   MonitorPort,
		NoLog:       false,
		NoSigs:      true,
		TLS:         true,
		TLSVerify:   true,
		TLSCaCert:   caCert,
		TLSCert:     serverCert,
		TLSKey:      serverKey,
		AllowNonTLS: false,
		TLSConfig:   tlsConfig,
	}

	s, err := server.NewServer(opts)
	if err != nil {
		panic(fmt.Sprintf("No NATS Server object returned (%v)", err))
	}

	l := logger.NewStdLogger(true, true, true, false, true)
	s.SetLogger(l, true, true)

	go s.Start()

	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		netAddr := s.Addr()
		if netAddr == nil {
			continue
		}
		addr := s.Addr().String()
		if addr == "" {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		_ = conn.Close()

		time.Sleep(25 * time.Millisecond)

		return s
	}
	panic("Unable to start secure NATS Server in Go Routine")
}

// RunServerWithName runs the NATS server in a go routine
func RunServerWithName(name string) *server.Server {
	return RunServerWithPortsAndName(ClientPort, MonitorPort, name)
}

// RunGatewayzStaticServer starts an http server with static content
func RunGatewayzStaticServer(wg *sync.WaitGroup) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/gatewayz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, GatewayzTestResponse())
	})
	srv := &http.Server{Addr: ":" + strconv.Itoa(StaticPort), Handler: mux}

	go func() {
		defer wg.Done()
		srv.ListenAndServe()
	}()
	return srv
}

// RunAccstatzStaticServer starts an http server with static content
func RunAccstatzStaticServer(wg *sync.WaitGroup) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/accstatz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, AccstatzTestResponse())
	})
	srv := &http.Server{Addr: ":" + strconv.Itoa(StaticPort), Handler: mux}

	go func() {
		defer wg.Done()
		srv.ListenAndServe()
	}()
	return srv
}

// RunLeafzStaticServer runs a leafz static server.
func RunLeafzStaticServer(wg *sync.WaitGroup) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/leafz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, leafzTestResponse())
	})
	srv := &http.Server{Addr: ":" + strconv.Itoa(StaticPort), Handler: mux}

	go func() {
		defer wg.Done()
		srv.ListenAndServe()
	}()
	return srv
}

// RunRoutezStaticServer runs a routez static server.
func RunRoutezStaticServer(wg *sync.WaitGroup) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/routez", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, RoutezTestResponse())
	})
	srv := &http.Server{Addr: ":" + strconv.Itoa(StaticPort), Handler: mux}

	go func() {
		defer wg.Done()
		srv.ListenAndServe()
	}()
	return srv
}

// RunJszStaticServer runs a jsz static server.
func RunJszStaticServer(wg *sync.WaitGroup) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/jsz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, JszTestResponse())
	})
	// JSZ collector also needs varz endpoint
	mux.HandleFunc("/varz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{
			"server_id": "SERVER_ID",
			"server_name": "test-server",
			"version": "2.10.0",
			"cluster": {"name": "test-cluster"}
		}`)
	})
	srv := &http.Server{Addr: ":" + strconv.Itoa(StaticPort), Handler: mux}

	go func() {
		defer wg.Done()
		srv.ListenAndServe()
	}()
	return srv
}

// RunServerWithPortsAndName runs the NATS server with a monitor port and a name in a go routine
func RunServerWithPortsAndName(cport, mport int, serverName string) *server.Server {
	var enableLogging bool

	resetPreviousHTTPConnections()

	// To enable debug/trace output in the NATS server,
	// flip the enableLogging flag.
	// enableLogging = true

	opts := &server.Options{
		ServerName: serverName,
		Host:       "127.0.0.1",
		Port:       cport,
		HTTPHost:   "127.0.0.1",
		HTTPPort:   mport,
		NoLog:      !enableLogging,
		NoSigs:     true,
	}

	s, err := server.NewServer(opts)
	if err != nil {
		panic(fmt.Sprintf("No NATS Server object returned (%v)", err))
	}

	if enableLogging {
		l := logger.NewStdLogger(true, true, true, false, true)
		s.SetLogger(l, true, true)
	}

	// Run server in Go routine.
	go s.Start()

	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		netAddr := s.Addr()
		if netAddr == nil {
			continue
		}
		addr := s.Addr().String()
		if addr == "" {
			time.Sleep(10 * time.Millisecond)
			// Retry. We might take a little while to open a connection.
			continue
		}
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			// Retry after 50ms
			time.Sleep(50 * time.Millisecond)
			continue
		}
		_ = conn.Close()

		// Wait a bit to give a chance to the server to remove this
		// "client" from its state, which may otherwise interfere with
		// some tests.
		time.Sleep(25 * time.Millisecond)

		return s
	}
	panic("Unable to start NATS Server in Go Routine")
}

// RunServerWithPorts runs the NATS server with a monitor port in a go routine
func RunServerWithPorts(cport, mport int) *server.Server {
	return RunServerWithPortsAndName(cport, mport, "")
}

var tempRoot = filepath.Join(os.TempDir(), "exporter")

// RunJetStreamServerWithPorts starts a JetStream server.
func RunJetStreamServerWithPorts(port, monitorPort int, domain string) (*server.Server, error) {
	opts := natsserver.DefaultTestOptions
	opts.Port = port
	opts.JetStream = true
	opts.JetStreamDomain = domain

	if _, err := os.Stat(tempRoot); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if err := os.MkdirAll(tempRoot, 0o755); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	tdir, err := os.MkdirTemp(tempRoot, "js-storedir-")
	if err != nil {
		return nil, err
	}

	opts.StoreDir, err = filepath.Abs(tdir)
	if err != nil {
		return nil, err
	}

	opts.HTTPHost = "127.0.0.1"
	opts.HTTPPort = monitorPort

	return natsserver.RunServer(&opts), nil
}

func resetPreviousHTTPConnections() {
	http.DefaultTransport = &http.Transport{}
}

// CreateClientConnSubscribeAndPublish creates a conn and publishes
func CreateClientConnSubscribeAndPublish(t *testing.T, secure bool) *nats.Conn {
	var nc *nats.Conn
	var err error

	if secure {
		clientCert := nats.ClientCert(clientCert, clientKey)
		caCert := nats.RootCAs(caCert)
		nc, err = nats.Connect(fmt.Sprintf("nats://127.0.0.1:%d", ClientPort), clientCert, caCert)
	} else {
		nc, err = nats.Connect(fmt.Sprintf("nats://localhost:%d", ClientPort))
	}

	if err != nil {
		t.Fatalf("Error creating client: %v\n", err)
	}

	ch := make(chan bool)
	if _, err = nc.Subscribe("foo", func(_ *nats.Msg) { ch <- true }); err != nil {
		t.Fatalf("unable to subscribe: %v", err)
	}
	if err := nc.Publish("foo", []byte("Hello")); err != nil {
		t.Fatalf("unable to publish: %v", err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatalf("flush error: %v", err)
	}
	// Wait for message
	<-ch
	return nc
}
