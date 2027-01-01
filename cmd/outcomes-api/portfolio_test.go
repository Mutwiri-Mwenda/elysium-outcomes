package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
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

func TestHistoryBoundary(t *testing.T) {
	rows := make([]h.NativeFill, 2000)
	for i := range rows {
		rows[i].Time = 10
	}
	rows[0].Time = 9
	data := map[string]any{}
	if got := historyPage(rows, 0, 20, 10000, data); len(got) != 1 || data["next"] != "10" {
		t.Fatal(data)
	}
	rows[0].Time = 10
	data = map[string]any{}
	if got := historyPage(rows, 10, 20, 3, data); len(got) != 3 || data["limited"] != true || data["next"] != nil {
		t.Fatal(data)
	}
	if historyPage(rows, 11, 20, 10000, data) != nil || historyPage(rows, 0, 9, 10000, data) != nil {
		t.Fatal("unbound time")
	}
	rows[0].Time = 12
	if historyPage(rows, 0, 20, 10000, data) != nil {
		t.Fatal("unsorted page")
	}
}

func TestAccountContinuity(t *testing.T) {
	const user = "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Type, User string }
		json.NewDecoder(r.Body).Decode(&req)
		if req.User != user {
			t.Error("owner changed")
		}
		switch req.Type {
		case "userRole":
			w.Write([]byte(`{"role":"agent","data":{"user":"other"}}`))
		case "userFees":
			w.Write([]byte(`{"userSpotAddRate":"-0.000001","userSpotCrossRate":"0.0002","activeReferralDiscount":"0.04"}`))
		case "referral":
			w.Write([]byte(`{"referredBy":null,"builderRewards":"0","unclaimedRewards":"1.01","referrerState":{"code":"private"}}`))
		case "userFillsByTime":
			w.Write([]byte(`[{"coin":"#14750","side":"A","px":"0.4","sz":"1","oid":2,"tid":9007199254740997,"fee":"-0.01","builderFee":"0","crossed":false,"feeToken":"USDC","time":23}]`))
		default:
			t.Error(req.Type)
		}
	}))
	defer srv.Close()
	cfg := h.DefaultRateLimitConfig()
	cfg.WeightPerMinute = 500
	cfg.BurstWeight = 300
	shared, err := h.NewRateLimiter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c, err := h.NewClient(h.Config{BaseURL: srv.URL, RateLimiter: shared, Network: h.Testnet})
	if err != nil {
		t.Fatal(err)
	}
	a := api{clients: map[h.Network]*h.Client{h.Testnet: c}}
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		publicReads(http.HandlerFunc(a.serve)).ServeHTTP(w, httptest.NewRequest("GET", "/api/balances/"+user+"/"+p+"?network=testnet", nil))
		return w
	}
	for path, fields := range map[string][]string{"profile": {`"role":"agent"`}, "terms": {"-0.000001", "1.01"}, "history": {"9007199254740997", `"crossed":false`, `"builderFee":"0"`}} {
		w := get(path)
		s := w.Body.String()
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(s, "private") || strings.Contains(s, "other") {
			t.Fatal(s)
		}
		for _, f := range fields {
			if !strings.Contains(s, f) {
				t.Fatal(s)
			}
		}
	}
	if get("link").Code != 404 {
		t.Fatal("unverified link")
	}
}

type registryPreview struct {
	*fakePreview
	core h.Address
}

func (f registryPreview) AccountLink(_ context.Context, emitter h.Address) (elysium.RegistryLink, elysium.Snapshot, error) {
	return elysium.RegistryLink{Emitter: emitter, Core: f.core}, f.snapshot(), nil
}
func TestLinkScope(t *testing.T) {
	const owner = "0xaaaaaAaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const emitter = "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	c, err := h.NewClient(h.Config{Network: h.Testnet})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		core         h.Address
		mode, status string
		code         int
	}{
		{h.Address(strings.ToLower(owner)), "", "match", 200}, {emitter, "", "different", 200}, {zeroAccount, "", "empty", 200}, {owner, "stale", "", 502},
	} {
		a := api{preview: registryPreview{&fakePreview{mode: tc.mode}, tc.core}, clients: map[h.Network]*h.Client{h.Testnet: c}}
		w := httptest.NewRecorder()
		a.serve(w, httptest.NewRequest("GET", "/api/balances/"+owner+"/link?network=testnet&emitter="+emitter, nil))
		if w.Code != tc.code || tc.code == 200 && (!strings.Contains(w.Body.String(), `"status":"`+tc.status+`"`) || !strings.Contains(w.Body.String(), "sequencer_attested")) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
