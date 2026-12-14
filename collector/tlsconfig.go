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
	"errors"
	"fmt"
	"os"
)

// NewTLSConfig builds the client TLS configuration for polling a NATS server
// monitoring endpoint over https, for use with NewHTTPClient. It returns nil
// when no file is given. caFile, when set, replaces the system roots.
// certFile and keyFile add a client certificate and must be set together.
func NewTLSConfig(caFile, certFile, keyFile string) (*tls.Config, error) {
	if caFile == "" && certFile == "" && keyFile == "" {
		return nil, nil
	}
	if certFile != "" && keyFile == "" {
		return nil, errors.New("a certificate is set without a key")
	}
	if keyFile != "" && certFile == "" {
		return nil, errors.New("a key is set without a certificate")
	}

	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		rootPEM, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read the CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(rootPEM) {
			return nil, fmt.Errorf("no certificates found in the CA file (%s)", caFile)
		}
		config.RootCAs = pool
	}
	if certFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("error loading the certificate/key pair (%s, %s): %w", certFile, keyFile, err)
		}
		config.Certificates = []tls.Certificate{cert}
	}
	return config, nil
}
