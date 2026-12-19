package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

type geckoTransport func(*http.Request) (*http.Response, error)

func (f geckoTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func mockGecko(status int, raw string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}
}
func geckoRead(c *geckoClient, suffix string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c.serve(context.Background(), w, httptest.NewRequest("GET", "/api/underlyings"+suffix, nil))
	return w
}

func TestGeckoMapping(t *testing.T) {
	for _, s := range []string{"BTC", "ETH", "HYPE", "SOL"} {
		a := assetFor("template:binaryPrice", "perp:"+s+"|threshold:123.45|time:20261218-2100")
		if a == nil || a.Symbol != s || a.Threshold != "123.45" {
			t.Fatal(s, a)
		}
	}
	if a := assetFor("Recurring", "class:priceBinary|underlying:SOL|targetPrice:60.193"); a == nil || a.Threshold != "60.193" {
		t.Fatal(a)
	}
	if a := assetFor("template:priceTouch", "perp:HYPE|target:80"); a == nil || a.Threshold != "80" {
		t.Fatal(a)
	}
	for _, pair := range [][2]string{{"template:priceTouch", "perp:BTC|perp:ETH|target:4"}, {"template:future", "perp:BTC"}, {"template:binaryPrice", "perp:xyz:BTC|threshold:2|time:20261218-2100"}, {"Recurring", "class:priceBinary|underlying:WBTC|targetPrice:1"}, {"template:priceTouch", "perp:SOL|target:-5"}} {
		if assetFor(pair[0], pair[1]) != nil {
			t.Fatal(pair)
		}
	}
}

func TestGeckoBatchCacheAndFreshness(t *testing.T) {
	c := newGecko("private-key")
	var calls atomic.Int32
	ready, release := make(chan struct{}), make(chan struct{})
	c.http.Transport = geckoTransport(func(req *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(ready)
		}
		<-release
		q := req.URL.Query()
		if req.URL.Scheme != "https" || req.URL.Host != "api.coingecko.com" || req.URL.Path != "/api/v3/simple/price" || q.Get("ids") != "bitcoin,ethereum,hyperliquid,solana" || req.Header.Get("x-cg-demo-api-key") != "private-key" || strings.Contains(req.URL.String(), "private-key") {
			t.Error("unsafe batch request")
		}
		for _, k := range []string{"include_market_cap", "include_24hr_vol", "include_24hr_change", "include_last_updated_at"} {
			if q.Get(k) != "true" {
				t.Error(k)
			}
		}
		now := time.Now().Unix()
		return mockGecko(200, fmt.Sprintf(`{"bitcoin":{"usd":9007199254740993.1234,"usd_market_cap":2e12,"usd_24h_vol":3.4,"usd_24h_change":-2.51e-3,"last_updated_at":%d},"ethereum":{"usd":100,"last_updated_at":%d},"solana":{"usd":4,"last_updated_at":%d},"hyperliquid":{"usd":23}}`, now, now-1000, now+120)), nil
	})
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			w := geckoRead(c, "")
			var s assetSnapshot
			if json.Unmarshal(w.Body.Bytes(), &s) != nil || s.Provider != "coingecko" || s.State != "fresh" || len(s.Quotes) != 2 || s.Quotes["ETH"].State != "stale" {
				t.Error("freshness or isolation", w.Body.String())
				return
			}
			q := s.Quotes["BTC"]
			if q.Price != "9007199254740993.1234" || q.Cap != "2000000000000" || q.Change != "-0.00251" || q.Volume != "3.4" {
				t.Error(q)
			}
		})
	}
	<-ready
	close(release)
	wg.Wait()
	a := geckoRead(c, "")
	b := geckoRead(c, "")
	if calls.Load() != 1 || a.Body.String() != b.Body.String() {
		t.Fatal("cache or coalescing failed")
	}
}

func TestGeckoChartScopeAndBudget(t *testing.T) {
	c := newGecko("private-key")
	c.budget = rate.NewLimiter(0, 1)
	calls := 0
	c.http.Transport = geckoTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/api/v3/coins/hyperliquid/market_chart" || r.URL.Query().Get("days") != "7" || r.URL.Query().Get("vs_currency") != "usd" {
			t.Error("chart params")
		}
		now := time.Now().UnixMilli()
		return mockGecko(200, fmt.Sprintf(`{"prices":[[%d,1.21],[%d,1.230001]]}`, now-3600000, now)), nil
	})
	for _, path := range []string{"/", "/hype", "/OTHER", "/coin/price"} {
		if geckoRead(c, path).Code != 404 {
			t.Fatal(path)
		}
	}
	for range 2 {
		w := geckoRead(c, "/HYPE")
		if !strings.Contains(w.Body.String(), `"price":"1.230001"`) {
			t.Fatal(w.Body.String())
		}
	}
	if !strings.Contains(geckoRead(c, "").Body.String(), "unavailable") || calls != 1 {
		t.Fatal("shared budget")
	}
	now := time.Now()
	for _, raw := range []string{`{"prices":[[1,1],[2,2]]}`, fmt.Sprintf(`{"prices":[[%d,1],[%d,2]]}`, now.UnixMilli(), now.UnixMilli()), fmt.Sprintf(`{"prices":[[%d,1],[%d,2]]}`, now.UnixMilli(), now.Add(time.Hour).UnixMilli())} {
		if parseAssets([]byte(raw), "BTC", now).Observed != nil {
			t.Fatal("bad timestamps accepted")
		}
	}
}

func TestGeckoUnavailableAndRedaction(t *testing.T) {
	if !strings.Contains(geckoRead(newGecko(""), "").Body.String(), "unavailable") {
		t.Fatal("missing credentials")
	}
	for _, status := range []int{0, 200, 302, 429} {
		c := newGecko("private-key")
		calls := 0
		c.http.Transport = geckoTransport(func(*http.Request) (*http.Response, error) {
			calls++
			if status == 0 {
				return nil, errors.New("private-key")
			}
			resp := mockGecko(status, "private-key"+strings.Repeat(" ", 512<<10))
			resp.Header.Set("Location", "https://example.org/private-key")
			return resp, nil
		})
		body := geckoRead(c, "").Body.String()
		if !strings.Contains(body, "unavailable") || strings.Contains(body, "private-key") || calls != 1 {
			t.Fatal("failure exposed or redirected")
		}
		if status == 429 {
			geckoRead(c, "/BTC")
			if calls != 1 {
				t.Fatal("missing backoff")
			}
		}
	}
}
