package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func TestPortfolioReadIsolation(t *testing.T) {
	const owner = "0x1111111111111111111111111111111111111111"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Type, User string }
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.User != owner {
			t.Error("wrong owner")
			return
		}
		switch q.Type {
		case "openOrders":
			w.Write([]byte(`[{"coin":"BTC","side":"A","limitPx":"1","sz":"5","oid":7,"timestamp":1},{"coin":"#14750","side":"B","limitPx":"0.2","sz":"2","oid":9007199254740993,"timestamp":1}]`))
		case "userFills":
			w.Write([]byte(`[{"coin":"#14750","side":"B","px":"0.2","sz":"2","startPosition":"0","closedPnl":"0","fee":"0.001","feeToken":"USDC","oid":9007199254740993,"tid":9007199254740995,"time":1}]`))
		default:
			t.Error(q.Type)
		}
	}))
	defer srv.Close()
	cfg := h.DefaultRateLimitConfig()
	cfg.WeightPerMinute = 800
	cfg.BurstWeight = 200
	limiter, e := h.NewRateLimiter(cfg)
	if e != nil {
		t.Fatal(e)
	}
	c, e := h.NewClient(h.Config{Network: h.Testnet, BaseURL: srv.URL, RateLimiter: limiter})
	if e != nil {
		t.Fatal(e)
	}
	a := api{clients: map[h.Network]*h.Client{h.Testnet: c, h.Mainnet: c}}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		publicReads(http.HandlerFunc(a.serve)).ServeHTTP(w, httptest.NewRequest("GET", "/api/balances/"+path, nil))
		return w
	}
	for _, kind := range []string{"orders", "fills"} {
		w := get(owner + "/" + kind + "?network=testnet")
		s := w.Body.String()
		if w.Code != 200 || strings.Contains(s, "BTC") || !strings.Contains(s, `"orderId":"9007199254740993"`) || !strings.Contains(s, owner) || w.Header().Get("Cache-Control") != "no-store" || kind == "fills" && (!strings.Contains(s, `"start":"0"`) || !strings.Contains(s, `"tradeId":"9007199254740995"`)) {
			t.Fatal(s)
		}
	}
	if get(owner+"/orders").Code != 400 || get("bad/fills?network=testnet").Code != 400 {
		t.Fatal("scope accepted")
	}
	a.fixture = true
	if get(owner+"/orders?network=testnet").Code != 404 {
		t.Fatal("fixture leaked")
	}
}
