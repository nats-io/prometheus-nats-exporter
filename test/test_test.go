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
	"fmt"
	"net"
	"net/http"
	"runtime"
	"sync"
	"testing"
)

func TestCreateClientConnSubscribeAndPublish(t *testing.T) {
	s := RunServer()
	defer s.Shutdown()

	CreateClientConnSubscribeAndPublish(t).Close()
}

func TestStaticServersListenOnReturn(t *testing.T) {
	// Tests poll a static server as soon as its Run function returns. If the
	// port is not bound by then, the connection is refused, and a collector
	// reports that as a server with no metrics.
	//
	// With one P, a goroutine started by the Run function does not run until
	// this one blocks in the dial below. Binding the port in that goroutine
	// then fails here every time, not only on a busy machine.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))

	servers := map[string]func(*sync.WaitGroup) *http.Server{
		"gatewayz": RunGatewayzStaticServer,
		"accstatz": RunAccstatzStaticServer,
		"leafz":    RunLeafzStaticServer,
		"routez":   RunRoutezStaticServer,
		"jsz":      RunJszStaticServer,
	}
	for name, run := range servers {
		t.Run(name, func(t *testing.T) {
			var wg sync.WaitGroup
			wg.Add(1)
			s := run(&wg)
			defer wg.Wait()
			defer s.Close()

			conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", StaticPort))
			if err != nil {
				t.Fatalf("Static server is not listening yet: %v", err)
			}
			conn.Close()
		})
	}
}
