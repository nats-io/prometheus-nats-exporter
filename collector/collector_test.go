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

package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	pet "github.com/nats-io/prometheus-nats-exporter/test"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// return fqName from parsing the Desc() field of a metric.
func parseDesc(desc string) string {
	// split on quotes.
	return strings.Split(desc, "\"")[1]
}

func verifyCollector(system, url string, endpoint string, cases map[string]float64, t *testing.T) {
	// create a new collector.
	servers := make([]*CollectedServer, 1)
	servers[0] = &CollectedServer{
		ID:  "id",
		URL: url,
	}
	coll := NewCollector(system, endpoint, "", servers)
	verifySpecificCollector(cases, coll, t)
}

func verifyJszCollector(url string, endpoint string, cases map[string]float64, t *testing.T) {
	// create a new collector.
	servers := make([]*CollectedServer, 1)
	servers[0] = &CollectedServer{
		ID:  "id",
		URL: url,
	}
	coll := NewJszCollector(endpoint, "", servers, []string{}, []string{})

	verifySpecificCollector(cases, coll, t)
}

func verifySpecificCollector(cases map[string]float64, coll prometheus.Collector, t *testing.T) {
	c := make(chan prometheus.Metric)
	go coll.Collect(c)
	for {
		select {
		case metric := <-c:
			pb := &dto.Metric{}
			if err := metric.Write(pb); err != nil {
				t.Fatalf("Unable to write metric: %v", err)
			}
			gauge := pb.GetGauge()
			val := gauge.GetValue()

			name := parseDesc(metric.Desc().String())
			expected, ok := cases[name]
			if ok {
				if val != expected {
					t.Fatalf("Expected %s=%v, got %v", name, expected, val)
				}
			}
		case <-time.After(10 * time.Millisecond):
			return
		}
	}
}

// To account for the metrics that share the same descriptor but differ in their variable label values,
// return a list of lists of label pairs for each of the supplied metric names.
func getLabelValues(system, url, endpoint string, metricNames []string) (map[string][]map[string]string, error) {
	servers := make([]*CollectedServer, 1)
	servers[0] = &CollectedServer{
		ID:  "id",
		URL: url,
	}
	coll := NewCollector(system, endpoint, "", servers)
	return getLabelValuesFromCollector(metricNames, coll)
}

// To account for the metrics that share the same descriptor but differ in their variable label values,
// return a list of lists of label pairs for each of the supplied metric names.
func getJszLabelValues(
	url, endpoint string,
	streamMetaKeys, consumerMetaKeys, metricNames []string,
) (map[string][]map[string]string, error) {
	servers := make([]*CollectedServer, 1)
	servers[0] = &CollectedServer{
		ID:  "id",
		URL: url,
	}
	coll := NewJszCollector(endpoint, "", servers, streamMetaKeys, consumerMetaKeys)
	return getLabelValuesFromCollector(metricNames, coll)
}

func getLabelValuesFromCollector(
	metricNames []string,
	coll prometheus.Collector,
) (map[string][]map[string]string, error) {
	labelValues := make(map[string][]map[string]string)
	namesMap := make(map[string]bool)
	for _, metricName := range metricNames {
		namesMap[metricName] = true
	}

	metrics := make(chan prometheus.Metric)
	done := make(chan bool)
	errs := make(chan error)

	// kick off the processing goroutine
	go func() {
		for {
			metric, more := <-metrics
			if more {
				metricName := parseDesc(metric.Desc().String())
				if _, ok := namesMap[metricName]; ok {
					pb := &dto.Metric{}
					if err := metric.Write(pb); err != nil {
						errs <- err
						return
					}

					labelMaps := labelValues[metricName]

					// build a map[string]string out of the []*dto.LabelPair
					labelMap := make(map[string]string)
					for _, labelPair := range pb.GetLabel() {
						labelMap[labelPair.GetName()] = labelPair.GetValue()
					}

					labelMaps = append(labelMaps, labelMap)
					labelValues[metricName] = labelMaps
				}
			} else {
				done <- true
				return
			}
		}
	}()

	// collect metrics
	coll.Collect(metrics)
	close(metrics)

	// return after the processing goroutine is done
	select {
	case err := <-errs:
		return nil, err
	case <-done:
		return labelValues, nil
	}
}

func verifyLabels(system, url, endpoint string, expectedLabels map[string]map[string]string, t *testing.T) {
	metricNames := make([]string, 0, len(expectedLabels))
	for metricName := range expectedLabels {
		metricNames = append(metricNames, metricName)
	}

	labelValues, err := getLabelValues(system, url, endpoint, metricNames)

	if err != nil {
		t.Fatalf("Failed to get label values: %v", err)
	}

	for metricName, expectedLabelSet := range expectedLabels {
		actualLabelSets, ok := labelValues[metricName]
		if !ok {
			t.Fatalf("Metric %s not found in collected metrics", metricName)
		}

		if len(actualLabelSets) == 0 {
			t.Fatalf("No label sets found for metric %s", metricName)
		}

		// Check if any of the actual label sets contains the expected labels
		found := false
		for _, actualLabelSet := range actualLabelSets {
			matches := true
			for expectedKey, expectedValue := range expectedLabelSet {
				if actualValue, ok := actualLabelSet[expectedKey]; !ok || actualValue != expectedValue {
					matches = false
					break
				}
			}
			if matches {
				found = true
				break
			}
		}

		if !found {
			t.Fatalf(
				"Expected labels %v not found in any label set for metric %s. Actual label sets: %v",
				expectedLabelSet, metricName, actualLabelSets)
		}
	}
}

type metricSample struct {
	labels map[string]string
	value  float64
}

func collectMetricSamples(
	system, url, endpoint, prefix string,
	metricNames []string,
) (map[string][]metricSample, error) {
	servers := []*CollectedServer{{ID: "id", URL: url}}
	return collectorSamples(NewCollector(system, endpoint, prefix, servers), metricNames)
}

// collectorSamples runs Collect on coll once and returns the samples of the
// named metrics, keyed by metric name.
func collectorSamples(coll prometheus.Collector, metricNames []string) (map[string][]metricSample, error) {
	wanted := make(map[string]struct{}, len(metricNames))
	for _, metricName := range metricNames {
		wanted[metricName] = struct{}{}
	}

	metrics := make(chan prometheus.Metric)
	go func() {
		coll.Collect(metrics)
		close(metrics)
	}()

	samples := make(map[string][]metricSample)
	for metric := range metrics {
		metricName := parseDesc(metric.Desc().String())
		if _, ok := wanted[metricName]; !ok {
			continue
		}
		pb := &dto.Metric{}
		if err := metric.Write(pb); err != nil {
			return nil, err
		}
		labels := make(map[string]string, len(pb.GetLabel()))
		for _, label := range pb.GetLabel() {
			labels[label.GetName()] = label.GetValue()
		}
		samples[metricName] = append(samples[metricName], metricSample{
			labels: labels,
			value:  pb.GetGauge().GetValue(),
		})
	}
	return samples, nil
}

func assertMetricSample(
	t *testing.T,
	samples map[string][]metricSample,
	metricName string,
	wantLabels map[string]string,
	wantValue float64,
) {
	t.Helper()
	for _, sample := range samples[metricName] {
		matches := true
		for label, value := range wantLabels {
			if sample.labels[label] != value {
				matches = false
				break
			}
		}
		if matches {
			if math.Abs(sample.value-wantValue) > 1e-9 {
				t.Fatalf("%s%v = %v, want %v", metricName, wantLabels, sample.value, wantValue)
			}
			return
		}
	}
	t.Fatalf("metric %s with labels %v not found in samples %v", metricName, wantLabels, samples[metricName])
}

func TestServerIDFromVarz(t *testing.T) {
	s := pet.RunServer()
	defer s.Shutdown()

	url := fmt.Sprintf("http://localhost:%d/", pet.MonitorPort)
	result := GetServerIDFromVarz(url, 2*time.Second)
	if len(result) < 1 || result[0] != 'N' {
		t.Fatalf("Unexpected server id: %v", result)
	}
}

func TestServerNameFromVarz(t *testing.T) {
	serverName := "nats-server"
	s := pet.RunServerWithName(serverName)
	defer s.Shutdown()

	url := fmt.Sprintf("http://localhost:%d/", pet.MonitorPort)
	result := GetServerNameFromVarz(url, 2*time.Second)
	if result != serverName {
		t.Fatalf("Unexpected server name: %v", result)
	}
}

func TestVarz(t *testing.T) {
	s := pet.RunServer()
	defer s.Shutdown()

	url := fmt.Sprintf("http://localhost:%d/", pet.MonitorPort)

	nc := pet.CreateClientConnSubscribeAndPublish(t)
	defer nc.Close()

	// see if we get the same stats as the original monitor testing code.
	// just for our monitoring_port

	cases := map[string]float64{
		"gnatsd_varz_total_connections": 2,
		"gnatsd_varz_connections":       1,
		"gnatsd_varz_in_msgs":           1,
		"gnatsd_varz_out_msgs":          1,
		"gnatsd_varz_in_bytes":          5,
		"gnatsd_varz_out_bytes":         5,
		"gnatsd_varz_subscriptions":     61,
	}

	verifyCollector(CoreSystem, url, "varz", cases, t)
}

func TestStartAndConfigLoadTimeVarz(t *testing.T) {
	s := pet.RunServer()
	defer s.Shutdown()

	varz, err := s.Varz(nil)
	if err != nil {
		t.Fatal(err)
	}

	url := fmt.Sprintf("http://localhost:%d/", pet.MonitorPort)

	nc := pet.CreateClientConnSubscribeAndPublish(t)
	defer nc.Close()

	// see if we get the same stats as the original monitor testing code.
	// just for our monitoring_port

	cases := map[string]float64{
		"gnatsd_varz_start":            float64(varz.Start.UnixMilli()),
		"gnatsd_varz_config_load_time": float64(varz.ConfigLoadTime.UnixMilli()),
	}

	verifyCollector(CoreSystem, url, "varz", cases, t)
}

func TestConnz(t *testing.T) {
	s := pet.RunServer()
	defer s.Shutdown()

	url := fmt.Sprintf("http://localhost:%d", pet.MonitorPort)
	// see if we get the same stats as the original monitor testing code.
	// just for our monitoring_port

	cases := map[string]float64{
		"gnatsd_connz_total_connections": 0,
		"gnatsd_connz_pending_bytes":     0,
		"gnatsd_varz_connections":        0,
	}

	verifyCollector(CoreSystem, url, "connz", cases, t)

	// Test with connections.

	cases = map[string]float64{
		"gnatsd_connz_total_connections": 1,
		"gnatsd_connz_pending_bytes":     0,
		"gnatsd_varz_connections":        1,
	}
	nc := pet.CreateClientConnSubscribeAndPublish(t)
	defer nc.Close()

	verifyCollector(CoreSystem, url, "connz", cases, t)
}

// /connz lists 1024 connections by default, the metrics must cover all of them.
func TestConnzMoreConnectionsThanDefaultLimit(t *testing.T) {
	const total = 1500
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := 1024
		if v := r.URL.Query().Get("limit"); v != "" {
			var err error
			if limit, err = strconv.Atoi(v); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		conns := make([]map[string]any, 0, total)
		for cid := 1; cid <= min(limit, total); cid++ {
			conn := map[string]any{"cid": cid, "kind": "Client", "in_msgs": 2, "subscriptions": 1}
			if r.URL.Query().Get("auth") == "true" {
				conn["account"] = "A"
			}
			conns = append(conns, conn)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"num_connections": len(conns), "total": total, "offset": 0, "limit": limit, "connections": conns,
		})
	}))
	defer ts.Close()

	for _, endpoint := range []string{"connz", "connz_detailed"} {
		t.Run(endpoint, func(t *testing.T) {
			samples, err := collectMetricSamples(CoreSystem, ts.URL, endpoint, "", []string{
				"gnatsd_connz_num_connections", "gnatsd_connz_total", "gnatsd_connz_subscriptions", "gnatsd_connz_uptime",
			})
			if err != nil {
				t.Fatalf("Unable to collect samples: %v", err)
			}
			server := map[string]string{"server_id": "id", "cid": ""}
			assertMetricSample(t, samples, "gnatsd_connz_total", server, total)
			assertMetricSample(t, samples, "gnatsd_connz_num_connections", server, total)
			assertMetricSample(t, samples, "gnatsd_connz_subscriptions", server, total)
			if endpoint == "connz_detailed" {
				if got := len(samples["gnatsd_connz_uptime"]); got != total {
					t.Fatalf("got the details of %d connections, want %d", got, total)
				}
				last := map[string]string{"cid": strconv.Itoa(total), "account": "A"}
				assertMetricSample(t, samples, "gnatsd_connz_subscriptions", last, 1)
			}
		})
	}
}

func TestHealthz(t *testing.T) {
	s := pet.RunServer()
	defer s.Shutdown()

	url := fmt.Sprintf("http://localhost:%d", pet.MonitorPort)
	// see if we get the same stats as the original monitor testing code.
	// just for our monitoring_port

	cases := map[string]float64{
		"gnatsd_healthz_status":       0,
		"gnatsd_healthz_status_value": 1,
	}

	verifyCollector(CoreSystem, url, "healthz", cases, t)

	// test after server shutdown
	s.Shutdown()

	cases = map[string]float64{
		"gnatsd_healthz_status_value": 0,
	}

	verifyCollector(CoreSystem, url, "healthz", cases, t)
}

func TestNoServer(t *testing.T) {
	url := fmt.Sprintf("http://localhost:%d", pet.MonitorPort)

	cases := map[string]float64{
		"gnatsd_connz_total_connections": 0,
		"gnatsd_varz_connections":        0,
	}

	verifyCollector(CoreSystem, url, "varz", cases, t)
}

func TestRegister(t *testing.T) {
	cs := &CollectedServer{
		ID:  "myid",
		URL: fmt.Sprintf("http://localhost:%d", pet.MonitorPort),
	}
	servers := make([]*CollectedServer, 0)
	servers = append(servers, cs)

	// check duplicates do not panic
	servers = append(servers, cs)

	NewCollector("test", "varz", "", servers)

	// test idenpotency.
	nc := NewCollector("test", "varz", "", servers)

	// test without a server (no error).
	if err := prometheus.Register(nc); err != nil {
		t.Fatal("Failed to register collector:", err)
	}
	if len(nc.(*NATSCollector).Stats) > 0 {
		t.Fatal("Did not expect to get collector stats.")
	}
	prometheus.Unregister(nc)

	// start a server
	s := pet.RunServer()
	defer s.Shutdown()

	// test collect with a server
	nc = NewCollector("test", "varz", "", servers)
	if err := prometheus.Register(nc); err != nil {
		t.Fatal("Failed to register collector:", err)
	}
	if len(nc.(*NATSCollector).Stats) == 0 {
		t.Fatalf("Expected to get collector stats.")
	}
	prometheus.Unregister(nc)

	// test collect with an invalid endpoint
	nc = NewCollector("test", "GARBAGE", "", servers)
	if err := prometheus.Register(nc); err != nil {
		t.Fatal("Failed to register collector:", err)
	}
	if len(nc.(*NATSCollector).Stats) > 0 {
		t.Fatal("Did not expect to get collector stats.")
	}
	prometheus.Unregister(nc)
}

func TestAllEndpoints(t *testing.T) {
	s := pet.RunServer()
	defer s.Shutdown()

	nc := pet.CreateClientConnSubscribeAndPublish(t)
	defer nc.Close()

	url := fmt.Sprintf("http://localhost:%d", pet.MonitorPort)
	// see if we get the same stats as the original monitor testing code.
	// just for our monitoring_port

	cases := map[string]float64{
		"gnatsd_varz_connections": 1,
	}
	verifyCollector(CoreSystem, url, "varz", cases, t)

	cases = map[string]float64{
		"gnatsd_routez_num_routes": 0,
	}
	verifyCollector(CoreSystem, url, "routez", cases, t)

	cases = map[string]float64{
		"gnatsd_subsz_num_subscriptions": 61,
	}
	verifyCollector(CoreSystem, url, "subsz", cases, t)

	cases = map[string]float64{
		"gnatsd_connz_total_connections": 1,
	}
	verifyCollector(CoreSystem, url, "connz", cases, t)

	cases = map[string]float64{
		"gnatsd_healthz_status": 0,
	}
	verifyCollector(CoreSystem, url, "healthz", cases, t)

	cases = map[string]float64{
		"gnatsd_accountz_expired":       0,
		"gnatsd_accountz_limit_exports": 0,
	}
	verifyCollector(CoreSystem, url, "accountz", cases, t)

}

func TestLeafzMetricLabels(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := pet.RunLeafzStaticServer(&wg)
	defer s.Close()

	url := fmt.Sprintf("http://localhost:%d", pet.StaticPort)

	// Test first expected label set
	expectedLabels1 := map[string]map[string]string{
		"gnatsd_leafz_conn_out_msgs": {
			"name":      "leafz_server",
			"account":   "$G",
			"ip":        "127.0.0.1",
			"port":      "6223",
			"server_id": "id",
		},
	}

	// Test second expected label set
	expectedLabels2 := map[string]map[string]string{
		"gnatsd_leafz_conn_out_msgs": {
			"name":      "",
			"account":   "$G",
			"ip":        "127.0.0.2",
			"port":      "6224",
			"server_id": "id",
		},
	}

	verifyLabels(CoreSystem, url, "leafz", expectedLabels1, t)
	verifyLabels(CoreSystem, url, "leafz", expectedLabels2, t)
}

func TestRoutezMetricLabels(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := pet.RunRoutezStaticServer(&wg)
	defer s.Close()

	url := fmt.Sprintf("http://localhost:%d", pet.StaticPort)
	expectedPooledRoute := map[string]map[string]string{
		"gnatsd_routez_route_pending_bytes": {
			"server_id":   "id",
			"rid":         "101",
			"remote_id":   "REMOTE_SERVER_ID",
			"remote_name": "route-peer",
			"account":     "",
			"ip":          "127.0.0.1",
			"port":        "6222",
		},
	}
	expectedPinnedRoute := map[string]map[string]string{
		"gnatsd_routez_route_pending_bytes": {
			"server_id":   "id",
			"rid":         "102",
			"remote_id":   "REMOTE_SERVER_ID",
			"remote_name": "route-peer",
			"account":     "APP",
			"ip":          "127.0.0.1",
			"port":        "6222",
		},
	}

	verifyLabels(CoreSystem, url, "routez", expectedPooledRoute, t)
	verifyLabels(CoreSystem, url, "routez", expectedPinnedRoute, t)
}

func TestRoutezMetrics(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := pet.RunRoutezStaticServer(&wg)
	defer s.Close()

	metricNames := []string{
		"gnatsd_routez_num_routes",
		"gnatsd_routez_server_id",
		"gnatsd_routez_server_name",
		"gnatsd_routez_route_info",
		"gnatsd_routez_route_pending_bytes",
		"gnatsd_routez_route_rtt_seconds",
		"gnatsd_routez_route_in_msgs",
		"gnatsd_routez_route_out_msgs",
		"gnatsd_routez_route_in_bytes",
		"gnatsd_routez_route_out_bytes",
		"gnatsd_routez_route_subscriptions",
		"gnatsd_routez_route_uptime_seconds",
		"gnatsd_routez_route_idle_seconds",
		"gnatsd_routez_route_start_time_seconds",
		"gnatsd_routez_route_last_activity_seconds",
	}
	url := fmt.Sprintf("http://localhost:%d", pet.StaticPort)
	samples, err := collectMetricSamples(CoreSystem, url, "routez", "", metricNames)
	if err != nil {
		t.Fatalf("Failed to collect routez metrics: %v", err)
	}

	assertMetricSample(t, samples, "gnatsd_routez_num_routes", map[string]string{"server_id": "id"}, 2)
	assertMetricSample(t, samples, "gnatsd_routez_server_id",
		map[string]string{"server_id": "id", "value": "ROUTEZ_SERVER_ID"}, 1)
	assertMetricSample(t, samples, "gnatsd_routez_server_name",
		map[string]string{"server_id": "id", "value": "routez-server"}, 1)

	routeLabels := map[string]string{"rid": "101", "account": ""}
	assertMetricSample(t, samples, "gnatsd_routez_route_info", map[string]string{
		"rid":           "101",
		"is_configured": "true",
		"did_solicit":   "true",
		"compression":   "s2_fast",
	}, 1)
	assertMetricSample(t, samples, "gnatsd_routez_route_pending_bytes", routeLabels, 4096)
	assertMetricSample(t, samples, "gnatsd_routez_route_rtt_seconds", routeLabels, 0.001234)
	assertMetricSample(t, samples, "gnatsd_routez_route_in_msgs", routeLabels, 1200)
	assertMetricSample(t, samples, "gnatsd_routez_route_out_msgs", routeLabels, 1300)
	assertMetricSample(t, samples, "gnatsd_routez_route_in_bytes", routeLabels, 24000)
	assertMetricSample(t, samples, "gnatsd_routez_route_out_bytes", routeLabels, 26000)
	assertMetricSample(t, samples, "gnatsd_routez_route_subscriptions", routeLabels, 42)
	assertMetricSample(t, samples, "gnatsd_routez_route_uptime_seconds", routeLabels, 93784)
	assertMetricSample(t, samples, "gnatsd_routez_route_idle_seconds", routeLabels, 5)
	assertMetricSample(t, samples, "gnatsd_routez_route_start_time_seconds", routeLabels,
		float64(time.Date(2026, time.August, 31, 16, 56, 56, 0, time.UTC).Unix()))
	assertMetricSample(t, samples, "gnatsd_routez_route_last_activity_seconds", routeLabels,
		float64(time.Date(2026, time.September, 1, 18, 59, 55, 0, time.UTC).Unix()))
	assertMetricSample(t, samples, "gnatsd_routez_route_pending_bytes",
		map[string]string{"rid": "102", "account": "APP"}, 64)
}

func TestRoutezDurationParsing(t *testing.T) {
	tests := []struct {
		name  string
		value string
		parse func(string) float64
		want  float64
	}{
		{"rtt", "1.234ms", routeRTTSeconds, 0.001234},
		{"empty rtt", "", routeRTTSeconds, 0},
		{"malformed rtt", "unknown", routeRTTSeconds, 0},
		{"uptime with day", "1d2h3m4s", routeDurationSeconds, 93784},
		{"empty uptime", "", routeDurationSeconds, 0},
		{"malformed uptime", "unknown", routeDurationSeconds, 0},
		{"idle", "2m3s", routeDurationSeconds, 123},
		{"empty idle", "", routeDurationSeconds, 0},
		{"malformed idle", "unknown", routeDurationSeconds, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.parse(test.value); math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("parse(%q) = %v, want %v", test.value, got, test.want)
			}
		})
	}
}

func TestRoutezPrefix(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := pet.RunRoutezStaticServer(&wg)
	defer s.Close()

	metricName := "nats_routez_route_pending_bytes"
	url := fmt.Sprintf("http://localhost:%d", pet.StaticPort)
	samples, err := collectMetricSamples(CoreSystem, url, "routez", "nats", []string{metricName})
	if err != nil {
		t.Fatalf("Failed to collect routez metrics: %v", err)
	}
	assertMetricSample(t, samples, metricName, map[string]string{"rid": "101"}, 4096)
}

func TestExpvarzMetrics(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := pet.RunExpvarzStaticServer(&wg)
	defer s.Close()

	servers := []*CollectedServer{{ID: "id", URL: fmt.Sprintf("http://localhost:%d", pet.StaticPort)}}
	coll := NewCollector(CoreSystem, "expvarz", "", servers)

	ch := make(chan prometheus.Metric)
	go func() {
		coll.Collect(ch)
		close(ch)
	}()
	got := make(map[string]*dto.Metric)
	for m := range ch {
		pb := &dto.Metric{}
		if err := m.Write(pb); err != nil {
			t.Fatalf("Unable to write metric: %v", err)
		}
		got[parseDesc(m.Desc().String())] = pb
	}

	cases := []struct {
		name    string
		counter bool
		want    float64
	}{
		{"gnatsd_expvarz_memstats_gc_cycles_total", true, 4200},
		{"gnatsd_expvarz_memstats_forced_gc_cycles_total", true, 3},
		{"gnatsd_expvarz_memstats_gc_pause_seconds_total", true, 2.5},
		{"gnatsd_expvarz_memstats_alloc_bytes_total", true, 987654321000},
		{"gnatsd_expvarz_memstats_heap_alloc_bytes", false, 1610612736},
		{"gnatsd_expvarz_memstats_heap_objects", false, 456789},
		{"gnatsd_expvarz_memstats_heap_inuse_bytes", false, 1879048192},
		{"gnatsd_expvarz_memstats_heap_released_bytes", false, 536870912},
		{"gnatsd_expvarz_memstats_next_gc_bytes", false, 2147483648},
		{"gnatsd_expvarz_memstats_sys_bytes", false, 4294967296},
		{"gnatsd_expvarz_memstats_last_gc_time_seconds", false, 1760000000.5},
		{"gnatsd_expvarz_memstats_gc_cpu_fraction", false, 0.125},
	}
	if len(got) != len(cases) {
		t.Fatalf("Expected %d metrics, got %d: %v", len(cases), len(got), got)
	}
	for _, c := range cases {
		pb, ok := got[c.name]
		if !ok {
			t.Fatalf("Metric %s not collected", c.name)
		}
		if (pb.GetCounter() != nil) != c.counter {
			t.Fatalf("Metric %s: expected counter=%v, got %v", c.name, c.counter, pb)
		}
		val := pb.GetGauge().GetValue()
		if c.counter {
			val = pb.GetCounter().GetValue()
		}
		if val != c.want {
			t.Fatalf("Expected %s=%v, got %v", c.name, c.want, val)
		}
		if l := pb.GetLabel(); len(l) != 1 || l[0].GetName() != "server_id" || l[0].GetValue() != "id" {
			t.Fatalf("Metric %s: expected only server_id=id, got %v", c.name, l)
		}
	}
}

func TestExpvarzPrefix(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := pet.RunExpvarzStaticServer(&wg)
	defer s.Close()

	metricName := "nats_expvarz_memstats_heap_released_bytes"
	url := fmt.Sprintf("http://localhost:%d", pet.StaticPort)
	samples, err := collectMetricSamples(CoreSystem, url, "expvarz", "nats", []string{metricName})
	if err != nil {
		t.Fatalf("Failed to collect expvarz metrics: %v", err)
	}
	assertMetricSample(t, samples, metricName, map[string]string{"server_id": "id"}, 536870912)
}

func TestExpvarzNoMetricsWithoutMemstats(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"no memstats": func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{}`) },
		"not found":   http.NotFound,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()

			coll := NewCollector(CoreSystem, "expvarz", "", []*CollectedServer{{ID: "id", URL: srv.URL}})
			ch := make(chan prometheus.Metric)
			go func() {
				coll.Collect(ch)
				close(ch)
			}()
			for m := range ch {
				t.Errorf("Unexpected metric %s", m.Desc())
			}
		})
	}
}

func TestAccountzMetricLabels(t *testing.T) {
	s := pet.RunServer()
	defer s.Shutdown()

	url := fmt.Sprintf("http://localhost:%d", pet.MonitorPort)

	// Test first expected label set
	expectedLabels1 := map[string]map[string]string{
		"gnatsd_accountz_client_connections": {
			"account_id":   "$G",
			"account_name": "$G",
			"server_id":    "id",
		},
	}

	expectedLabels2 := map[string]map[string]string{
		"gnatsd_accountz_client_connections": {
			"account_id":   "$SYS",
			"account_name": "$SYS",
			"server_id":    "id",
		},
	}

	expectedLabels3 := map[string]map[string]string{
		"gnatsd_accountz_limit_exports": {
			"account_id":   "$SYS",
			"account_name": "$SYS",
			"server_id":    "id",
		},
	}

	expectedLabels4 := map[string]map[string]string{
		"gnatsd_accountz_subscriptions": {
			"account_id":   "$SYS",
			"account_name": "$SYS",
			"server_id":    "id",
		},
	}

	verifyLabels(CoreSystem, url, "accountz", expectedLabels1, t)
	verifyLabels(CoreSystem, url, "accountz", expectedLabels2, t)
	verifyLabels(CoreSystem, url, "accountz", expectedLabels3, t)
	verifyLabels(CoreSystem, url, "accountz", expectedLabels4, t)
}

func TestJetStreamMetrics(t *testing.T) {
	clientPort := 4229
	monitorPort := 8229
	s, err := pet.RunJetStreamServerWithPorts(clientPort, monitorPort, "ABC")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.RemoveAll(s.StoreDir())
		s.Shutdown()
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", monitorPort)
	nc, err := nats.Connect(fmt.Sprintf("nats://localhost:%d", clientPort))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		t.Fatal(err)
	}

	_, err = js.AddStream(&nats.StreamConfig{
		Name: "foo",
	})
	if err != nil {
		t.Fatal(err)
	}

	sub, err := js.SubscribeSync("foo", nats.Durable("my-name"))
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Unsubscribe()

	js.Publish("foo", []byte("bar1"))
	js.Publish("foo", []byte("bar2"))
	js.Publish("foo", []byte("bar3"))
	time.Sleep(5 * time.Second)

	cases := map[string]float64{
		"jetstream_server_total_streams":   1,
		"jetstream_server_total_consumers": 1,
	}
	verifyJszCollector(url, "all", cases, t)
}

func TestJetStreamMetricLabels(t *testing.T) {
	clientPort := 4229
	monitorPort := 8229
	s, err := pet.RunJetStreamServerWithPorts(clientPort, monitorPort, "ABC")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.RemoveAll(s.StoreDir())
		s.Shutdown()
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", monitorPort)
	nc, err := nats.Connect(fmt.Sprintf("nats://localhost:%d", clientPort))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		t.Fatal(err)
	}

	streamName := "myStr"
	existingStreamK := "streamFoo"
	streamV := "bar"
	missingStreamK := "missingStreamFoo"
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     streamName,
		Metadata: map[string]string{existingStreamK: streamV},
	})
	if err != nil {
		t.Fatal(err)
	}

	consumerName := "myCon"
	existingConsumerK := "consFoo"
	consumerV := "baz"
	missingConsumerK := "missingConsFoo"
	consumerConfig := nats.ConsumerConfig{Name: consumerName, Metadata: map[string]string{existingConsumerK: consumerV}}
	_, err = js.AddConsumer(streamName, &consumerConfig)
	if err != nil {
		t.Fatal(err)
	}

	// expected label keys
	existingStreamLabelKey := "stream_meta_" + existingStreamK
	missingStreamLabelKey := "stream_meta_" + missingStreamK
	existingConsumerLabelKey := "consumer_meta_" + existingConsumerK
	missingConsumerLabelKey := "consumer_meta_" + missingConsumerK

	streamMetric := "jetstream_stream_total_bytes"
	consumerMetric := "jetstream_consumer_num_ack_pending"
	labelValues, err := getJszLabelValues(
		url,
		"all",
		[]string{existingStreamK, missingStreamK},
		[]string{existingConsumerK, missingConsumerK},
		[]string{streamMetric, consumerMetric},
	)
	if err != nil {
		t.Fatalf("Unexpected error getting labels for %s metrics: %v", consumerMetric, err)
	}

	streamMaps, found := labelValues[streamMetric]
	if !found || len(streamMaps) != 1 {
		t.Fatalf("No info found for metric: %v", streamMetric)
	}
	streamLabels := streamMaps[0]
	if val := streamLabels[existingStreamLabelKey]; val != streamV {
		t.Fatalf("Unexpected value of stream label %s: \"%s\"", existingStreamLabelKey, val)
	}
	if _, ok := streamLabels[missingStreamLabelKey]; !ok {
		t.Fatalf("Stream label %s for missing metadata value is missing", missingStreamLabelKey)
	}
	if val := streamLabels[missingStreamLabelKey]; val != "" {
		t.Fatalf("Unexpected value of stream label %s: \"%s\"", missingStreamLabelKey, val)
	}

	consumerMaps, found := labelValues[consumerMetric]
	if !found || len(consumerMaps) != 1 {
		t.Fatalf("No info found for metric: %v", consumerMetric)
	}
	consumerLabels := consumerMaps[0]

	if val := consumerLabels[existingStreamLabelKey]; val != streamV {
		t.Fatalf("Value of consumer label %s has unexpected value \"%s\"", existingStreamLabelKey, val)
	}
	if _, ok := consumerLabels[missingStreamLabelKey]; !ok {
		t.Fatalf("Consumer label %s for missing stream metadata value is missing", missingStreamLabelKey)
	}
	if val := consumerLabels[missingStreamLabelKey]; val != "" {
		t.Fatalf("Unexpected value of consumer label %s: \"%s\"", missingStreamLabelKey, val)
	}
	if val := consumerLabels[existingConsumerLabelKey]; val != consumerV {
		t.Fatalf("Value of consumer label %s has unexpected value \"%s\"", existingConsumerLabelKey, val)
	}
	if _, ok := consumerLabels[missingConsumerLabelKey]; !ok {
		t.Fatalf("Consumer label %s for missing consumer metadata value is missing", missingConsumerLabelKey)
	}
	if val := consumerLabels[missingConsumerLabelKey]; val != "" {
		t.Fatalf("Unexpected value of consumer label %s: \"%s\"", missingConsumerLabelKey, val)
	}
}

func TestJetStreamSourceMetrics(t *testing.T) {
	clientPort := 4230
	monitorPort := 8230
	s, err := pet.RunJetStreamServerWithPorts(clientPort, monitorPort, "ABC")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.RemoveAll(s.StoreDir())
		s.Shutdown()
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", monitorPort)
	nc, err := nats.Connect(fmt.Sprintf("nats://localhost:%d", clientPort))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		t.Fatal(err)
	}

	// Create a source stream
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     "source-stream",
		Subjects: []string{"source.*"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create a stream with sources
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     "target-stream",
		Subjects: []string{"target.*"},
		Sources: []*nats.StreamSource{
			{
				Name: "source-stream",
				External: &nats.ExternalStream{
					APIPrefix:     "$JS.EXT.API",
					DeliverPrefix: "$JS.EXT.DELIVER",
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Publish some messages to the source stream
	js.Publish("source.test", []byte("message1"))
	js.Publish("source.test", []byte("message2"))
	time.Sleep(2 * time.Second)

	// Test WITH external map
	expectedLabels := map[string]map[string]string{
		"jetstream_stream_source_lag": {
			"source_name":    "source-stream",
			"source_api":     "$JS.EXT.API",
			"source_deliver": "$JS.EXT.DELIVER",
			"stream_name":    "target-stream",
		},
		"jetstream_stream_source_active_duration_ns": {
			"source_name":    "source-stream",
			"source_api":     "$JS.EXT.API",
			"source_deliver": "$JS.EXT.DELIVER",
			"stream_name":    "target-stream",
		},
	}

	verifyLabels(JetStreamSystem, url, "streams", expectedLabels, t)
}

func TestJetStreamSourceMetricsWithoutExternal(t *testing.T) {
	clientPort := 4231
	monitorPort := 8231
	s, err := pet.RunJetStreamServerWithPorts(clientPort, monitorPort, "ABC")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.RemoveAll(s.StoreDir())
		s.Shutdown()
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", monitorPort)
	nc, err := nats.Connect(fmt.Sprintf("nats://localhost:%d", clientPort))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		t.Fatal(err)
	}

	// Create a source stream
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     "source-stream-no-ext",
		Subjects: []string{"source.*"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create a stream with sources (no external config)
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     "target-stream-no-ext",
		Subjects: []string{"target.*"},
		Sources: []*nats.StreamSource{
			{
				Name: "source-stream-no-ext",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Publish some messages to the source stream
	js.Publish("source.test", []byte("message1"))
	js.Publish("source.test", []byte("message2"))
	time.Sleep(2 * time.Second)

	// Test WITHOUT external map (empty strings for source_api and source_deliver)
	expectedLabels := map[string]map[string]string{
		"jetstream_stream_source_lag": {
			"source_name":    "source-stream-no-ext",
			"source_api":     "",
			"source_deliver": "",
			"stream_name":    "target-stream-no-ext",
		},
		"jetstream_stream_source_active_duration_ns": {
			"source_name":    "source-stream-no-ext",
			"source_api":     "",
			"source_deliver": "",
			"stream_name":    "target-stream-no-ext",
		},
	}

	verifyLabels(JetStreamSystem, url, "streams", expectedLabels, t)
}

// gatherJsz scrapes a jsz collector through a registry, as /metrics does, so duplicate series
// and label mismatches fail the scrape instead of passing unnoticed.
func gatherJsz(url, endpoint string, streamMetaKeys []string) (map[string][]map[string]string, error) {
	reg := prometheus.NewRegistry()
	coll := NewJszCollector(endpoint, "", []*CollectedServer{{ID: "id", URL: url}}, streamMetaKeys, nil)
	if err := reg.Register(coll); err != nil {
		return nil, err
	}
	mfs, err := reg.Gather()
	if err != nil {
		return nil, err
	}
	series := make(map[string][]map[string]string)
	for _, mf := range mfs {
		for _, m := range mf.GetMetric() {
			labels := make(map[string]string)
			for _, lp := range m.GetLabel() {
				labels[lp.GetName()] = lp.GetValue()
			}
			series[mf.GetName()] = append(series[mf.GetName()], labels)
		}
	}
	return series, nil
}

func sourceFilters(series []map[string]string, stream string) []string {
	var filters []string
	for _, labels := range series {
		if labels["stream_name"] == stream {
			filters = append(filters, labels["source_filter"])
		}
	}
	slices.Sort(filters)
	return filters
}

func TestJetStreamSourceMetricsSameOrigin(t *testing.T) {
	clientPort := 4232
	monitorPort := 8232
	s, err := pet.RunJetStreamServerWithPorts(clientPort, monitorPort, "ABC")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.RemoveAll(s.StoreDir())
		s.Shutdown()
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", monitorPort)
	nc, err := nats.Connect(fmt.Sprintf("nats://localhost:%d", clientPort))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	// nats.JetStream's AddStream rejects some of these sources by mistake: it checks them
	// against the server's source list, which comes back in map order.
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err = js.CreateStream(ctx, jetstream.StreamConfig{Name: "events", Subjects: []string{"evt.>"}}); err != nil {
		t.Fatal(err)
	}
	ext := &jetstream.ExternalStream{APIPrefix: "$JS.EXT.API", DeliverPrefix: "$JS.EXT.DELIVER"}
	tr := func(trs ...string) []jetstream.SubjectTransformConfig {
		var cfg []jetstream.SubjectTransformConfig
		for i := 0; i < len(trs); i += 2 {
			cfg = append(cfg, jetstream.SubjectTransformConfig{Source: trs[i], Destination: trs[i+1]})
		}
		return cfg
	}
	durable := func(name string) *jetstream.StreamConsumerSource {
		return &jetstream.StreamConsumerSource{Name: name, DeliverSubject: "deliver." + name}
	}
	tests := []struct {
		stream  string
		sources []*jetstream.StreamSource
		want    []string
	}{
		{
			// A cross-account origin sourced once per filter subject.
			stream: "filters",
			sources: []*jetstream.StreamSource{
				{Name: "events", External: ext, FilterSubject: "evt.a"},
				{Name: "events", External: ext, FilterSubject: "evt.b"},
			},
			want: []string{"evt.a", "evt.b"},
		},
		{
			// Every pair here is a distinct source to the server.
			stream: "transforms",
			sources: []*jetstream.StreamSource{
				{Name: "events"},
				{Name: "events", FilterSubject: "evt.a"},
				{Name: "events", SubjectTransforms: tr("evt.a", "evt.a")},
				{Name: "events", SubjectTransforms: tr("evt.a", "x.a")},
				{Name: "events", SubjectTransforms: tr("evt.a", "y.a")},
				{Name: "events", SubjectTransforms: tr("", "z.>")},
				{Name: "events", SubjectTransforms: tr("evt.b", "x.b,c", "evt.d", "x.d")},
				{Name: "events", SubjectTransforms: tr("evt.b", "x.b", "c,evt.d", "x.d")},
			},
			want: []string{
				"",
				"> -> z.>",
				"evt.a",
				"evt.a -> evt.a",
				"evt.a -> x.a",
				"evt.a -> y.a",
				"evt.b -> x.b, c,evt.d -> x.d",
				"evt.b -> x.b,c, evt.d -> x.d",
			},
		},
		{
			// /jsz doesn't report the consumer name that tells durable consumer sources
			// apart, so both are skipped.
			stream: "durable",
			sources: []*jetstream.StreamSource{
				{Name: "events", Consumer: durable("c1")},
				{Name: "events", Consumer: durable("c2")},
				{Name: "events", FilterSubject: "evt.a"},
			},
			want: []string{"evt.a"},
		},
	}
	for _, tc := range tests {
		if _, err = js.CreateStream(ctx, jetstream.StreamConfig{Name: tc.stream, Sources: tc.sources}); err != nil {
			t.Fatalf("%s: %v", tc.stream, err)
		}
	}
	time.Sleep(2 * time.Second)

	series, err := gatherJsz(url, "streams", nil)
	if err != nil {
		t.Fatal(err)
	}
	metrics := []string{"jetstream_stream_source_lag", "jetstream_stream_source_active_duration_ns"}
	for _, tc := range tests {
		for _, m := range metrics {
			if got := sourceFilters(series[m], tc.stream); !slices.Equal(got, tc.want) {
				t.Fatalf("%s of stream %s: source_filter values\ngot  %q\nwant %q", m, tc.stream, got, tc.want)
			}
		}
	}
}

func TestJetStreamSourceAndMirrorMetricsWithStreamMetaKeys(t *testing.T) {
	clientPort := 4233
	monitorPort := 8233
	s, err := pet.RunJetStreamServerWithPorts(clientPort, monitorPort, "ABC")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.RemoveAll(s.StoreDir())
		s.Shutdown()
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/", monitorPort)
	nc, err := nats.Connect(fmt.Sprintf("nats://localhost:%d", clientPort))
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		t.Fatal(err)
	}

	streams := []*nats.StreamConfig{
		{Name: "events", Subjects: []string{"evt.>"}},
		{Name: "copy", Metadata: map[string]string{"team": "a"}, Sources: []*nats.StreamSource{{Name: "events"}}},
		{Name: "replica", Metadata: map[string]string{"team": "b"}, Mirror: &nats.StreamSource{Name: "events"}},
	}
	for _, cfg := range streams {
		if _, err = js.AddStream(cfg); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(2 * time.Second)

	series, err := gatherJsz(url, "all", []string{"team"})
	if err != nil {
		t.Fatal(err)
	}
	for m, want := range map[string]string{
		"jetstream_stream_source_lag":                "a",
		"jetstream_stream_source_active_duration_ns": "a",
		"jetstream_stream_mirror_lag":                "b",
		"jetstream_stream_mirror_active_duration_ns": "b",
	} {
		if len(series[m]) != 1 || series[m][0]["stream_meta_team"] != want {
			t.Fatalf("%s: want one series with stream_meta_team=%q, got %v", m, want, series[m])
		}
	}
}

func TestMapKeys(t *testing.T) {
	m := map[string]any{
		"foo": "bar",
		"baz": "quux",
		"nested": map[string]any{
			"foo": "bar",
			"baz": "quux",
			"nested": map[string]any{
				"foo": "bar",
				"baz": "quux",
			},
		},
	}
	expected := map[string]struct{}{
		"foo":               {},
		"baz":               {},
		"nested_foo":        {},
		"nested_baz":        {},
		"nested_nested_foo": {},
		"nested_nested_baz": {},
	}
	keys := mapKeys(m, "")
	if !maps.Equal(keys, expected) {
		t.Fatalf("expected %v, got %v", expected, keys)
	}
}

func TestJetStreamAccountMetricsWithJSInfo(t *testing.T) {
	jsInfo := pet.JszAccountsTestResponse()
	jsInfoBytes, err := json.Marshal(jsInfo)
	if err != nil {
		t.Fatalf("Error marshaling JSInfo: %v", err)
	}

	// Create a test server to serve responses using JSInfo
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Logf("Test server received request for: %s", r.URL.Path)
		switch r.URL.Path {
		case "/varz":
			w.Header().Set("Content-Type", "application/json")
			response := `{"server_id":"SERVER_ID","name":"nats-server"}`
			fmt.Fprintln(w, response)
			t.Logf("Sending varz response: %s", response)
		case "/jsz":
			w.Header().Set("Content-Type", "application/json")
			if _, err := w.Write(jsInfoBytes); err != nil {
				t.Errorf("Error writing JSInfo response: %v", err)
			}
			t.Logf("Sending JSInfo response with %d accounts", len(jsInfo.AccountDetails))
		default:
			t.Logf("Not found: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	// Create a new collector
	servers := make([]*CollectedServer, 1)
	servers[0] = &CollectedServer{
		ID:  "SERVER_ID",
		URL: ts.URL,
	}
	t.Logf("Server URL: %s", ts.URL)
	coll := NewCollector(JetStreamSystem, "accounts", "", servers)
	t.Logf("Collector created with system=%s, endpoint=%s", JetStreamSystem, "accounts")

	// Collect the metrics
	c := make(chan prometheus.Metric)
	foundMetrics := make(map[string]bool)
	expectedMetrics := []string{
		"jetstream_account_max_memory",
		"jetstream_account_max_storage",
		"jetstream_account_memory_used",
		"jetstream_account_storage_used",
	}

	// Expected values for each account based on the JSInfo struct
	expectedValues := map[string]map[string]float64{
		"account1": {
			"jetstream_account_max_memory":   1073741824,  // 1 GB
			"jetstream_account_max_storage":  10737418240, // 10 GB
			"jetstream_account_memory_used":  234567890,   // ~223 MB
			"jetstream_account_storage_used": 3456789012,  // ~3.2 GB
		},
		"account2": {
			"jetstream_account_max_memory":   536870912,  // 512 MB
			"jetstream_account_max_storage":  5368709120, // 5 GB
			"jetstream_account_memory_used":  123456789,  // ~117 MB
			"jetstream_account_storage_used": 1356789012, // ~1.3 GB
		},
	}

	// Track which metrics were found with their account names
	receivedCount := 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		for metric := range c {
			receivedCount++
			pb := &dto.Metric{}
			if err := metric.Write(pb); err != nil {
				t.Errorf("Unable to write metric: %v", err)
				continue
			}

			name := parseDesc(metric.Desc().String())
			t.Logf("Received metric: %s", name)

			// Find the account name from the labels
			var accountName string
			for _, label := range pb.GetLabel() {
				if label.GetName() == "account" {
					accountName = label.GetValue()
					t.Logf("Found account label: %s", accountName)
					break
				}
			}

			// Check if this is one of the account metrics we're interested in
			for _, metricName := range expectedMetrics {
				if name == metricName {
					// Verify metrics for the different accounts
					var expected float64
					switch accountName {
					case "account1":
						expected = expectedValues["account1"][name]
						if pb.GetGauge().GetValue() != expected {
							t.Errorf("For account %s, expected %s=%v, got %v",
								accountName, name, expected, pb.GetGauge().GetValue())
						}
						foundMetrics[name+"_account1"] = true
					case "account2":
						expected = expectedValues["account2"][name]
						if pb.GetGauge().GetValue() != expected {
							t.Errorf("For account %s, expected %s=%v, got %v",
								accountName, name, expected, pb.GetGauge().GetValue())
						}
						foundMetrics[name+"_account2"] = true
					}
				}
			}
		}
	}()

	// Collect the metrics
	coll.Collect(c)
	close(c)

	// Wait for processing to complete
	<-done

	t.Logf("Received %d metrics in total", receivedCount)
	t.Logf("Found metrics: %v", foundMetrics)

	// Verify that we found all expected metrics for both accounts
	if len(foundMetrics) != len(expectedMetrics)*2 {
		t.Errorf("Did not find all expected metrics. Found: %v", foundMetrics)
	}
}

func TestIpqueueszTimeout(t *testing.T) {
	release := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer s.Close()
	defer close(release)

	coll := NewIpqueueszCollector("", "", false, []*CollectedServer{{ID: "id", URL: s.URL}})
	metrics := make(chan prometheus.Metric, 2)
	done := make(chan struct{})
	go func() {
		coll.Collect(metrics)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(7 * time.Second):
		t.Fatal("Collection did not time out for a stalled endpoint")
	}
	if len(metrics) != 0 {
		t.Fatal("Expected no metrics after a request timeout")
	}
}

func TestIpqueuesz(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	s := pet.RunIpqueueszStaticServer(&wg)
	defer s.Close()

	url := fmt.Sprintf("http://localhost:%d", pet.StaticPort)
	servers := []*CollectedServer{{ID: "id", URL: url}}
	collect := func(coll prometheus.Collector) map[string][2]float64 {
		ch := make(chan prometheus.Metric)
		go func() { coll.Collect(ch); close(ch) }()
		got := map[string][2]float64{}
		for m := range ch {
			pb := &dto.Metric{}
			if err := m.Write(pb); err != nil {
				t.Fatalf("Unable to write metric: %v", err)
			}
			var queue string
			for _, l := range pb.GetLabel() {
				if l.GetName() == "server_id" && l.GetValue() != "id" {
					t.Fatalf("Unexpected server_id %q", l.GetValue())
				}
				if l.GetName() == "queue" {
					queue = l.GetValue()
				}
			}
			v := got[queue]
			switch parseDesc(m.Desc().String()) {
			case "gnatsd_ipqueuesz_pending":
				v[0] = pb.GetGauge().GetValue()
			case "gnatsd_ipqueuesz_in_progress":
				v[1] = pb.GetGauge().GetValue()
			default:
				t.Fatalf("Unexpected metric %s", m.Desc())
			}
			got[queue] = v
		}
		return got
	}

	const idle = "[ACC:A] stream 'IDLE' messages"
	for _, tc := range []struct {
		filter string
		all    bool
		queues int
	}{
		{queues: 3},
		{all: true, queues: 4},
		// The filter contains a space, so it must be query-escaped.
		{filter: " messages", queues: 2},
		{filter: " messages", all: true, queues: 3},
	} {
		got := collect(NewIpqueueszCollector("", tc.filter, tc.all, servers))
		if len(got) != tc.queues {
			t.Fatalf("filter %q all %v: expected %d queues, got %v", tc.filter, tc.all, tc.queues, got)
		}
		if v := got["[ACC:A] stream 'ORDERS' messages"]; v != [2]float64{81234, 512} {
			t.Fatalf("Unexpected pending/in_progress %v", v)
		}
		if v, ok := got[idle]; ok != tc.all || v != [2]float64{} {
			t.Fatalf("filter %q all %v: unexpected idle queue in %v", tc.filter, tc.all, got)
		}
		if _, ok := got["System recvQ"]; ok != (tc.filter == "") {
			t.Fatalf("Filter %q not applied: %v", tc.filter, got)
		}
	}

	want := collect(NewIpqueueszCollector("", "", false, servers))
	if got := collect(NewCollector(CoreSystem, "ipqueuesz", "", servers)); !maps.Equal(got, want) {
		t.Fatalf("Expected NewCollector to report %v, got %v", want, got)
	}
}
