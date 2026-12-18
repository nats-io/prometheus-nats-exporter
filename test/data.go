// Copyright 2021-2023 The NATS Authors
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
	"time"

	"github.com/nats-io/nats-server/v2/server"
)

// GatewayzTestResponse is static data for tests
func GatewayzTestResponse() string {
	return `{
	"server_id": "SERVER_ID",
	"now": "2021-05-07T18:13:47.70796395Z",
	"name": "server_name",
	"host": "1.2.3.4",
	"port": 7222,
	"outbound_gateways": {
		"gwa0": {
			"configured": true,
			"connection": {
				"cid": 217,
				"ip": "8.8.8.8",
				"port": 7222,
				"start": "2021-05-07T04:09:37.199417434Z",
				"last_activity": "2021-05-07T18:13:46.638957061Z",
				"rtt": "80.711681ms",
				"uptime": "1d2h3m4s",
				"idle": "1d0h0m0s",
				"pending_bytes": 0,
				"in_msgs": 0,
				"out_msgs": 656564,
				"in_bytes": 0,
				"out_bytes": 506772014,
				"subscriptions": 10,
				"name": "nameE3",
				"tls_version": "1.3",
				"tls_cipher_suite": "TLS_AES_128_GCM_SHA256"
			}
		}
	},
	"inbound_gateways": {
		"gwa0": [
			{
				"configured": false,
				"connection": {
					"cid": 215,
					"ip": "2.3.4.5",
					"port": 34528,
					"start": "2021-05-07T04:04:12.542011131Z",
					"last_activity": "2021-05-07T04:04:12.72102885Z",
					"rtt": "84.178305ms",
					"uptime": "14h9m35s",
					"idle": "14h9m34s",
					"pending_bytes": 0,
					"in_msgs": 6,
					"out_msgs": 0,
					"in_bytes": 0,
					"out_bytes": 0,
					"subscriptions": 0,
					"name": "name5T",
					"tls_version": "1.3",
					"tls_cipher_suite": "TLS_AES_128_GCM_SHA256"
				}
			},
			{
				"configured": false,
				"connection": {
					"cid": 216,
					"ip": "2.3.4.6",
					"port": 49922,
					"start": "2021-05-07T04:09:33.765969461Z",
					"last_activity": "2021-05-07T18:13:38.277460462Z",
					"rtt": "85.411315ms",
					"uptime": "14h4m13s",
					"idle": "9s",
					"pending_bytes": 0,
					"in_msgs": 5367657,
					"out_msgs": 0,
					"in_bytes": 220785260,
					"out_bytes": 0,
					"subscriptions": 0,
					"name": "nameE3",
					"tls_version": "1.3",
					"tls_cipher_suite": "TLS_AES_128_GCM_SHA256"
				}
			},
			{
				"configured": false,
				"connection": {
					"cid": 214,
					"ip": "2.3.4.7",
					"port": 34416,
					"start": "2021-05-07T04:04:09.985755017Z",
					"last_activity": "2021-05-07T04:04:10.158700657Z",
					"rtt": "81.210233ms",
					"uptime": "14h9m37s",
					"idle": "14h9m37s",
					"pending_bytes": 0,
					"in_msgs": 6,
					"out_msgs": 0,
					"in_bytes": 0,
					"out_bytes": 0,
					"subscriptions": 0,
					"name": "nameW4",
					"tls_version": "1.3",
					"tls_cipher_suite": "TLS_AES_128_GCM_SHA256"
				}
			}
		]
	}
}
`

}

// AccstatzTestResponse is static data for tests
func AccstatzTestResponse() string {
	return `{
	"server_id": "SERVER_ID",
	"now": "2021-05-07T18:13:47.70796395Z",
	"account_statz": [
		{
	      "acc": "$G",
	      "conns": 100,
	      "leafnodes": 0,
	      "total_conns": 1000,
	      "sent": {
	        "msgs": 0,
	        "bytes": 0
	      },
	      "received": {
	        "msgs": 35922,
	        "bytes": 4574155
	      },
	      "slow_consumers": 0
	    },
		{
	      "acc": "$A",
	      "conns": 0,
	      "leafnodes": 0,
	      "total_conns": 0,
	      "sent": {
	        "msgs": 0,
	        "bytes": 0
	      },
	      "received": {
	        "msgs": 0,
	        "bytes": 0
	      },
	      "slow_consumers": 0
	    }
	]
}
`
}

func leafzTestResponse() string {
	return `{
	"server_id": "NC2FJCRMPBE5RI5OSRN7TKUCWQONCKNXHKJXCJIDVSAZ6727M7MQFVT3",
	"now": "2019-08-27T09:07:05.841132-06:00",
	"leafnodes": 1,
	"leafs": [
		{
			"name": "leafz_server",
			"account": "$G",
			"ip": "127.0.0.1",
			"port": 6223,
			"rtt": "200µs",
			"in_msgs": 0,
			"out_msgs": 10000,
			"in_bytes": 0,
			"out_bytes": 1280000,
			"subscriptions": 1,
			"subscriptions_list": [
				"foo"
			]
		},
		{
			"account": "$G",
			"ip": "127.0.0.2",
			"port": 6224,
			"rtt": "400µs",
			"in_msgs": 20,
			"out_msgs": 20000,
			"in_bytes": 30,
			"out_bytes": 2560000,
			"subscriptions": 2,
			"subscriptions_list": [
				"foo",
				"bar"
			]
		}
	]
}`
}

// RoutezTestResponse is static data for routez tests.
func RoutezTestResponse() string {
	return `{
	"server_id": "ROUTEZ_SERVER_ID",
	"server_name": "routez-server",
	"now": "2026-09-01T19:00:00Z",
	"num_routes": 2,
	"routes": [
		{
			"rid": 101,
			"remote_id": "REMOTE_SERVER_ID",
			"remote_name": "route-peer",
			"did_solicit": true,
			"is_configured": true,
			"ip": "127.0.0.1",
			"port": 6222,
			"start": "2026-08-31T16:56:56Z",
			"last_activity": "2026-09-01T18:59:55Z",
			"rtt": "1.234ms",
			"uptime": "1d2h3m4s",
			"idle": "5s",
			"pending_size": 4096,
			"in_msgs": 1200,
			"out_msgs": 1300,
			"in_bytes": 24000,
			"out_bytes": 26000,
			"subscriptions": 42,
			"compression": "s2_fast"
		},
		{
			"rid": 102,
			"remote_id": "REMOTE_SERVER_ID",
			"remote_name": "route-peer",
			"did_solicit": true,
			"is_configured": false,
			"ip": "127.0.0.1",
			"port": 6222,
			"start": "2026-09-01T18:00:00Z",
			"last_activity": "2026-09-01T18:59:59Z",
			"rtt": "900us",
			"uptime": "1h",
			"idle": "1s",
			"pending_size": 64,
			"in_msgs": 2200,
			"out_msgs": 2300,
			"in_bytes": 44000,
			"out_bytes": 46000,
			"subscriptions": 7,
			"account": "APP",
			"compression": "s2_fast"
		}
	]
}`
}

// JszTestResponse is static data for tests
func JszTestResponse() string {
	return `{
  "memory": 0,
  "storage": 0,
  "reserved_memory": 0,
  "reserved_storage": 0,
  "accounts": 1,
  "ha_assets": 0,
  "api": {
    "level": 2,
    "total": 2,
    "errors": 0
  },
  "server_id": "test_srv",
  "now": "2026-02-05T13:26:59.579137Z",
  "config": {
    "max_memory": 25769803776,
    "max_storage": 164756938752,
    "store_dir": "/tmp/nats/jetstream",
    "sync_interval": 120000000000,
    "strict": true
  },
  "limits": {},
  "streams": 1,
  "consumers": 0,
  "messages": 0,
  "bytes": 0,
  "account_details": [
    {
      "name": "$G",
      "id": "$G",
      "memory": 0,
      "storage": 0,
      "reserved_memory": 18446744073709551615,
      "reserved_storage": 18446744073709551615,
      "accounts": 0,
      "ha_assets": 0,
      "api": {
        "level": 0,
        "total": 2,
        "errors": 0
      },
      "stream_detail": [
        {
          "name": "test-stream",
          "created": "2026-02-05T13:25:33.398032Z",
          "cluster": {
            "leader": "NCPHOZHAPLS57BTXBSSAGS4G56KXHUCW5PT737UL2FER5WNGGWW4TSHY"
          },
          "state": {
            "messages": 0,
            "bytes": 0,
            "first_seq": 0,
            "first_ts": "0001-01-01T00:00:00Z",
            "last_seq": 0,
            "last_ts": "0001-01-01T00:00:00Z",
            "consumer_count": 0
          }
        }
      ]
    }
  ],
  "total": 1
}`
}

// JszAccountsTestResponse returns a JSInfo struct populated with test account data
func JszAccountsTestResponse() server.JSInfo {
	now, _ := time.Parse(time.RFC3339, "2025-04-08T11:48:45.890609686Z")

	return server.JSInfo{
		ID:       "SERVER_ID",
		Now:      now,
		Disabled: false,
		Config: server.JetStreamConfig{
			MaxMemory: 1073741824,  // 1 GB
			MaxStore:  10737418240, // 10 GB
			StoreDir:  "/data/jetstream",
			Domain:    "test-domain",
		},
		Streams:   8,
		Consumers: 0,
		Messages:  603,
		Bytes:     1488595,
		Meta: &server.MetaClusterInfo{
			Name:     "test-cluster",
			Leader:   "test-leader",
			Replicas: nil,
			Size:     9,
		},
		AccountDetails: []*server.AccountDetail{
			{
				Name: "account1",
				Id:   "ACC1",
				JetStreamStats: server.JetStreamStats{
					Memory:         234567890,
					Store:          3456789012,
					ReservedMemory: 1073741824,
					ReservedStore:  10737418240,
					Accounts:       1,
				},
			},
			{
				Name: "account2",
				Id:   "ACC2",
				JetStreamStats: server.JetStreamStats{
					Memory:         123456789,
					Store:          1356789012,
					ReservedMemory: 536870912,
					ReservedStore:  5368709120,
					Accounts:       1,
				},
			},
		},
	}
}

// ExpvarzTestResponse is static /debug/vars data for tests, trimmed to the
// memstats fields the collector reads plus a few it ignores.
func ExpvarzTestResponse() string {
	return `{
"cmdline": ["nats-server", "--config", "/etc/nats-config/nats.conf"],
"memstats": {
	"Alloc": 1610612736,
	"TotalAlloc": 987654321000,
	"Sys": 4294967296,
	"Mallocs": 123456789,
	"Frees": 123000000,
	"HeapAlloc": 1610612736,
	"HeapSys": 3758096384,
	"HeapIdle": 1879048192,
	"HeapInuse": 1879048192,
	"HeapReleased": 536870912,
	"HeapObjects": 456789,
	"NextGC": 2147483648,
	"LastGC": 1760000000500000000,
	"PauseTotalNs": 2500000000,
	"PauseNs": [1000, 2000, 3000],
	"NumGC": 4200,
	"NumForcedGC": 3,
	"GCCPUFraction": 0.125,
	"EnableGC": true,
	"DebugGC": false,
	"BySize": [{"Size": 0, "Mallocs": 0, "Frees": 0}]
}
}`
}
