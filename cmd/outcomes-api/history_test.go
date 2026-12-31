package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHistoryAPIValidationAndEmpty(t *testing.T) {
	for _, path := range []string{"/api/markets/1/book/0/history?range=100y", "/api/markets/01/book/0/history", "/api/markets/1/book/2/history", "/api/markets/1/book/0/history?network=bad", "/api/markets/1/book/0/history?start=0&end=9999999999999", "/api/markets/1/book/0/history?interval=1", "/api/markets/1/book/0/history?range=1h&range=1d", "/api/markets/1/book/0/history?owner=secret"} {
		w := httptest.NewRecorder()
		api{}.serveHistory(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 {
			t.Fatalf("invalid history query accepted %s: %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	api{fixture: true}.serveHistory(w, httptest.NewRequest("GET", "/api/markets/1/book/0/history?network=testnet&range=30d", nil))
	var response map[string]any
	if json.Unmarshal(w.Body.Bytes(), &response) != nil || w.Code != 200 || response["kind"] != "historical_fixture" || len(response["points"].([]any)) != 0 {
		t.Fatal(w.Body.String())
	}
}
func TestHistoryUsesExistingGETAdmission(t *testing.T) {
	app := newApplication(api{fixture: true})
	defer app.stopWorkers()
	for _, method := range []string{"POST", "DELETE"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(method, "/api/markets/1/book/0/history", nil).WithContext(context.Background()))
		if w.Code != 405 {
			t.Fatal("history write admitted")
		}
	}
}

func TestNativeHistoryCachingAndExactContract(t *testing.T) {
	var calls atomic.Int32
	stamp := time.Now().Add(-time.Minute).Truncate(time.Minute).UnixMilli()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprintf(w, `[{"t":%d,"T":%d,"s":"#10","i":"1m","o":"0.4","c":"0.5","h":"0.6","l":"0.2","v":"9007199254740993","n":18446744073709551615}]`, stamp, stamp+59999)
	}))
	defer source.Close()
	config := hip4.DefaultRateLimitConfig()
	config.WeightPerMinute = 880
	config.BurstWeight = 120
	limiter, _ := hip4.NewRateLimiter(config)
	client, err := hip4.NewClient(hip4.Config{Network: hip4.Mainnet, BaseURL: source.URL, RateLimiter: limiter})
	if err != nil {
		t.Fatal(err)
	}
	a := api{clients: map[hip4.Network]*hip4.Client{hip4.Mainnet: client}, nativeHistoryCache: newReadCache()}
	path := fmt.Sprintf("/api/markets/1/book/0/history?range=1h&start=%d&end=%d", time.Now().Add(-time.Hour).UnixMilli(), time.Now().UnixMilli())
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		a.serveHistory(w, httptest.NewRequest("GET", path, nil))
		var body struct {
			Preferred string              `json:"preferredSource"`
			Native    nativeHistoryResult `json:"native"`
		}
		if json.Unmarshal(w.Body.Bytes(), &body) != nil || w.Code != 200 || body.Preferred != "hyperliquid_native" || len(body.Native.Candles) != 1 || body.Native.Candles[0]["volume"] != "9007199254740993" || body.Native.Candles[0]["trades"] != "18446744073709551615" {
			t.Fatal(w.Body.String())
		}
	}
	if calls.Load() != 1 {
		t.Fatal("history cache did not coalesce native reads", calls.Load())
	}
}
