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

// prometheus-nats-exporter
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/nats-io/prometheus-nats-exporter/exporter"
)

func TestAddServers(t *testing.T) {
	server := func(id string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/varz" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			fmt.Fprintf(w, `{"server_id":"id-%s","server_name":"name-%s"}`, id, id)
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	first, second := server("a"), server("b")
	for _, tt := range []struct {
		name           string
		useID, useName bool
		args, want     []string
	}{
		{"default", false, false, []string{first, second}, []string{first, second}},
		{"id", true, false, []string{first, second}, []string{"id-a", "id-b"}},
		{"name", false, true, []string{first, second}, []string{"name-a", "name-b"}},
		{"explicit tag", true, false, []string{"custom," + first, second}, []string{"custom", "id-b"}},
		{"id takes precedence", true, true, []string{first}, []string{"id-a"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := exporter.GetDefaultExporterOptions()
			opts.UseInternalServerID, opts.UseServerName = tt.useID, tt.useName
			var ids, urls []string
			err := addServers(tt.args, opts, func(id, url string) error {
				ids = append(ids, id)
				urls = append(urls, url)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(ids, tt.want) || !reflect.DeepEqual(urls, []string{first, second}[:len(tt.args)]) {
				t.Fatalf("got IDs %v and URLs %v, want IDs %v for %v", ids, urls, tt.want, tt.args)
			}
		})
	}
}
