package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

var historyRanges = map[string]time.Duration{"15m": 15 * time.Minute, "1h": time.Hour, "4h": 4 * time.Hour, "1d": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "all": 30 * 24 * time.Hour}

func (a api) serveHistory(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Path) > 256 || len(r.URL.RawQuery) > 192 {
		jsonError(w, 400, "History query too large")
		return
	}
	id, side, encoding, err := streamIdentity(strings.TrimSuffix(r.URL.Path, "/history") + "/stream")
	if err != nil {
		jsonError(w, 400, "Invalid history identity")
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		jsonError(w, 400, "Invalid history query")
		return
	}
	for key, values := range query {
		if len(values) != 1 || !(key == "network" || key == "range" || key == "start" || key == "end" || key == "interval") {
			jsonError(w, 400, "Invalid history query")
			return
		}
	}
	network := hip4.Network(query.Get("network"))
	if network == "" {
		network = hip4.Mainnet
	}
	if network != hip4.Mainnet && network != hip4.Testnet {
		jsonError(w, 400, "Invalid history network")
		return
	}
	window := query.Get("range")
	if window == "" {
		window = "1h"
	}
	duration, ok := historyRanges[window]
	if !ok {
		jsonError(w, 400, "Unsupported history range")
		return
	}
	end := time.Now().UnixMilli()
	start := end - duration.Milliseconds()
	for _, field := range []string{"start", "end"} {
		if raw := query.Get(field); raw != "" {
			v, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || v < 0 || strconv.FormatInt(v, 10) != raw {
				jsonError(w, 400, "Invalid history timestamp")
				return
			}
			if field == "start" {
				start = v
			} else {
				end = v
			}
		}
	}
	interval := int64(5000)
	if duration > 4*time.Hour {
		interval = 60000
	}
	if duration > 24*time.Hour {
		interval = 3600000
	}
	if raw := query.Get("interval"); raw != "" {
		v, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || (v != 5000 && v != 60000 && v != 300000 && v != 3600000 && v != 86400000) {
			jsonError(w, 400, "Unsupported history interval")
			return
		}
		interval = v
	}
	if start < 0 || end < start || end-start > (30*24*time.Hour).Milliseconds() || end > time.Now().Add(2*time.Second).UnixMilli() {
		jsonError(w, 400, "Invalid history window")
		return
	}
	coin, _ := encoding.Coin()
	response := map[string]any{"network": network, "outcome": id, "side": side, "encoding": strconv.FormatUint(uint64(encoding), 10), "coin": coin, "kind": "kataret_recorded", "status": "empty", "partial": true, "range": window, "interval": strconv.FormatInt(interval, 10), "points": []any{}, "coverageStart": nil, "coverageEnd": nil, "samplePeriodMs": "5000", "gaps": "Missing intervals are not interpolated", "recordingError": nil}
	if a.fixture {
		response["kind"] = "historical_fixture"
	}
	if a.history != nil {
		points, kind, recordingError, e := a.history.Query(network, encoding, start, end, interval)
		if e != nil {
			jsonError(w, 503, "Recorded history unavailable")
			return
		}
		response["kind"] = kind
		response["points"] = points
		if recordingError != "" {
			response["recordingError"] = recordingError
		}
		if len(points) > 0 {
			response["status"] = "partial"
			response["coverageStart"] = points[0].Time
			response["coverageEnd"] = points[len(points)-1].Time
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(response)
}
