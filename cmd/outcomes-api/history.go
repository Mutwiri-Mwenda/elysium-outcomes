package main

import (
	"context"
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
	native := a.nativeHistory(r, network, encoding, window, start, end, query)
	response["native"] = native
	response["preferredSource"] = response["kind"]
	response["recordedCoverageStart"] = response["coverageStart"]
	response["recordedCoverageEnd"] = response["coverageEnd"]
	response["coverageBasis"] = "quote_source_time"
	if native.Status == "available" {
		response["status"] = "partial"
		response["coverageBasis"] = "native_bar_open"
		response["coverageStart"] = native.Candles[0]["time"]
		response["coverageEnd"] = native.Candles[len(native.Candles)-1]["time"]
		response["preferredSource"] = "hyperliquid_native"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	raw, err := json.Marshal(response)
	if err != nil || len(raw) > 2<<20 {
		jsonError(w, 502, "History response limit exceeded")
		return
	}
	w.Write(raw)
}

// Native history shares the existing bounded read cache and egress admission.
// Both success and unavailable results are negatively/positively cached; no
// browser can turn an unsupported market into an aggressive native retry loop.
type nativeHistoryResult struct {
	Status     string              `json:"status"`
	ObservedAt *time.Time          `json:"observedAt"`
	Candles    []map[string]string `json:"candles"`
}

func (a api) nativeHistory(r *http.Request, network hip4.Network, encoding hip4.OutcomeEncoding, window string, start, end int64, query url.Values) nativeHistoryResult {
	empty := nativeHistoryResult{Status: "unavailable", Candles: []map[string]string{}}
	if a.fixture || a.nativeHistoryCache == nil || a.clients[network] == nil {
		return empty
	}
	interval := map[string]string{"15m": "1m", "1h": "1m", "4h": "5m", "1d": "15m", "7d": "1h", "30d": "1h", "all": "1h"}[window]
	if raw := query.Get("interval"); raw != "" {
		interval = map[string]string{"5000": "1m", "60000": "1m", "300000": "5m", "3600000": "1h", "86400000": "1d"}[raw]
	}
	cacheKey := "native-history:" + string(network) + ":" + strconv.FormatUint(uint64(encoding), 10) + ":" + window + ":" + interval + ":" + strconv.FormatInt(end/60000, 10)
	if query.Has("start") || query.Has("end") {
		cacheKey += ":" + strconv.FormatInt(start, 10) + ":" + strconv.FormatInt(end, 10)
	}
	root := r.Context()
	if a.marketStream != nil {
		root = a.marketStream.root
	}
	value, _, ok := a.nativeHistoryCache.get(r.Context(), root, cacheKey, time.Minute, func(ctx context.Context) cachedRead {
		result := nativeHistoryResult{Status: "empty", ObservedAt: func() *time.Time { now := time.Now().UTC(); return &now }(), Candles: []map[string]string{}}
		rows, err := a.clients[network].OutcomeCandles(ctx, encoding, interval, uint64(start), uint64(end))
		if err != nil {
			result.Status = "unavailable"
		} else {
			if len(rows) > 2048 {
				rows = rows[len(rows)-2048:]
			}
			for _, row := range rows {
				if row.Start < uint64(start) {
					continue
				}
				result.Candles = append(result.Candles, map[string]string{"time": strconv.FormatUint(row.Start, 10), "endTime": strconv.FormatUint(row.End, 10), "coin": string(row.Coin), "interval": row.Interval, "open": row.Open.String(), "close": row.Close.String(), "high": row.High.String(), "low": row.Low.String(), "volume": row.Volume.String(), "trades": strconv.FormatUint(row.Trades, 10)})
			}
			if len(result.Candles) > 0 {
				result.Status = "available"
			}
		}
		raw, err := json.Marshal(result)
		if err != nil || len(raw) > 2<<20 {
			return cachedRead{body: []byte(`{"status":"unavailable","candles":[]}`), code: 200}
		}
		return cachedRead{body: raw, code: 200}
	})
	if !ok || json.Unmarshal(value.body, &empty) != nil {
		return nativeHistoryResult{Status: "unavailable", Candles: []map[string]string{}}
	}
	return empty
}
