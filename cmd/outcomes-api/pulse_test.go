package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func TestPulseGeckoValidation(t *testing.T) {
	const end int64 = 1797681600000
	const step int64 = 14400000
	row := func(ms int64, values string) string { return fmt.Sprintf("[%d,%s]", ms, values) }
	good := row(end, "9007199254740993.0001,9007199254740993.0002,1.25,10")
	earlier := row(end-2*step, "2,4,1,3")
	bars := geckoBars([]byte("["+earlier+","+good+"]"), "7", end)
	if len(bars) != 2 || bars[1].Time != end-step || bars[1].Open != "9007199254740993.0001" || bars[0].Time != end-step*3 {
		t.Fatal(bars)
	}
	for _, bad := range []string{good + "," + good, good + "," + earlier, row(end+step, "2,3,1,2"), row(end-100, "2,3,1,2"), row(end-1800000, "2,3,1,2"), row(end, "5,3,1,2"), row(end, "2,3,1,4"), row(end, "0,3,0,2"), row(end, "2,3,2.01,2"), row(end, "2,3,1,null"), row(end, "1,2,1"), row(end, "1,2,1,1,2")} {
		if geckoBars([]byte("["+bad+"]"), "7", end) != nil {
			t.Fatal(bad)
		}
	}
}

func TestPulseGeckoScope(t *testing.T) {
	c := newGecko("mock-key")
	calls := 0
	c.http.Transport = geckoTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.coingecko.com" || r.URL.Scheme != "https" || r.URL.Query().Get("days") != "7" || r.URL.Query().Get("vs_currency") != "usd" || !strings.HasSuffix(r.URL.Path, "/ohlc") || r.Header.Get("x-cg-demo-api-key") != "mock-key" {
			t.Error("unexpected OHLC request")
		}
		stamp := time.Now().UnixMilli() / 14400000 * 14400000
		return mockGecko(200, fmt.Sprintf("[[%d,1.01,2,1,1.12]]", stamp)), nil
	})
	for symbol := range assetIDs {
		for range 2 {
			w := geckoRead(c, "/"+symbol+"/ohlc/7")
			var got chartData
			if json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Bars) != 1 || got.Symbol != symbol || got.Interval != 14400000 || got.State != "fresh" || got.Provider != "coingecko" {
				t.Fatal(w.Body.String())
			}
		}
	}
	for _, bad := range []string{"/BTC/ohlc/0", "/ETH/ohlc/365", "/unknown/ohlc/7", "/BTC/ohlc/1/2"} {
		if geckoRead(c, bad).Code != 404 {
			t.Error(bad)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}

func TestPulseLive(t *testing.T) {
	if os.Getenv("PULSE_LIVE") != "1" {
		t.Skip("opt-in public mainnet reads")
	}
	cfg := hip4.DefaultRateLimitConfig()
	cfg.WeightPerMinute = 880
	cfg.BurstWeight = 120
	limiter, e := hip4.NewRateLimiter(cfg)
	if e != nil {
		t.Fatal(e)
	}
	c, e := hip4.NewClient(hip4.Config{Network: hip4.Mainnet, RateLimiter: limiter})
	if e != nil {
		t.Fatal(e)
	}
	defer c.CloseIdleConnections()
	root, stop := context.WithTimeout(context.Background(), 35*time.Second)
	defer stop()
	feed := pulseFeed{client: c, cache: newReadCache()}
	read := func(page string) chartData {
		w := httptest.NewRecorder()
		feed.serve(root, w, httptest.NewRequest("GET", "/", nil), "BTC", "4h", page)
		var v chartData
		if json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal("invalid page")
		}
		return v
	}
	read("live")
	v := read("0")
	if len(v.Bars) == 0 {
		t.Fatal("missing REST data")
	}
	t.Log("REST", len(v.Bars), v.State)
	for root.Err() == nil {
		if got := read("live"); len(got.Bars) > 0 {
			t.Log("WS", got.State, got.Bars[0].Time)
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("missing websocket data")
}
