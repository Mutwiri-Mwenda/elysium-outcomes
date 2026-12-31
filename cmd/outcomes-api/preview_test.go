package main

import (
	"context"
	"encoding/json"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/capabilities"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakePreview struct {
	mode  string
	calls int
}

func (f *fakePreview) snapshot() elysium.Snapshot {
	f.calls++
	now := time.Now().UTC()
	if f.mode == "stale" {
		now = now.Add(-3 * time.Second)
	}
	receipt := now
	if f.mode == "futureReceipt" {
		receipt = now.Add(time.Hour)
	}
	if f.mode == "oldReceipt" {
		receipt = now.Add(-time.Hour)
	}
	return elysium.Snapshot{Height: 123, TimeMS: uint64(now.UnixMilli()), ObservedAt: receipt}
}

func (f *fakePreview) L2Book(context.Context, h.OutcomeEncoding) (elysium.Book, elysium.Snapshot, error) {
	s := f.snapshot()
	b := elysium.Book{Data: h.OrderBook{Network: h.Testnet, Time: s.TimeMS, Coin: "#10", Levels: [2][]h.BookLevel{{{Price: "0.4", Quantity: "5", OrderCount: 1}}, {{Price: "0.6", Quantity: "2", OrderCount: 1}}}}, Spot: "0.5"}
	if f.mode == "invalid" {
		b.Data.Coin = "#11"
	}
	if f.mode == "unavailable" {
		return b, s, elysium.ErrMalformed
	}
	return b, s, nil
}

func (f *fakePreview) OutcomeStatus(context.Context, h.OutcomeID) (elysium.Status, elysium.Snapshot, error) {
	p := h.Decimal("0.5")
	switch f.mode {
	case "active":
		return elysium.Status{Code: 1}, f.snapshot(), nil
	case "scalar":
		return elysium.Status{Code: 2, Payout: &p}, f.snapshot(), nil
	case "outside":
		p = "1.01"
		return elysium.Status{Code: 2, Payout: &p}, f.snapshot(), nil
	case "question":
		q := uint32(1)
		return elysium.Status{Code: 2, Payout: &p, Question: &q}, f.snapshot(), nil
	}
	return elysium.Status{Code: 3, Payout: &p}, f.snapshot(), nil
}

func (f *fakePreview) SpotBalance(context.Context, h.Address, h.OutcomeEncoding) (h.SpotBalance, elysium.Snapshot, error) {
	return h.SpotBalance{Coin: "+10", Total: "20", Hold: "0", EntryNotional: "12"}, f.snapshot(), nil
}

func TestPreviewPolicy(t *testing.T) {
	for _, op := range []string{"orderBooks", "outcomeBalances", "settlementReporting"} {
		if !capabilities.PreferNative(h.Testnet, op) || capabilities.PreferNative(h.Mainnet, op) {
			t.Fatal(op)
		}
	}
	for _, op := range []string{"userFills", "openOrders", "marketDiscovery", "accountBalances", "orderSubmission", "orderCancellation"} {
		if capabilities.PreferNative(h.Testnet, op) {
			t.Fatal(op)
		}
	}
}

func TestWholeProviderFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"coin":"#10","time":99,"levels":[[{"px":"0.1","sz":"9","n":1}],[{"px":"0.2","sz":"7","n":1}]]}`))
	}))
	defer srv.Close()
	for _, mode := range []string{"native", "stale", "oldReceipt", "futureReceipt", "invalid", "unavailable", "fixture", "mainnet", "status", "balance"} {
		n := h.Testnet
		if mode == "mainnet" {
			n = h.Mainnet
		}
		client, e := h.NewClient(h.Config{Network: n, BaseURL: srv.URL})
		if e != nil {
			t.Fatal(e)
		}
		f := &fakePreview{mode: mode}
		a := api{preview: f, clients: map[h.Network]*h.Client{n: client}, fixture: mode == "fixture"}
		path := "/api/markets/1/book/0"
		if mode == "status" {
			path = "/api/markets/1/settlement"
		}
		if mode == "balance" {
			path = "/api/balances/0x1111111111111111111111111111111111111111/1/0"
		}
		w := httptest.NewRecorder()
		a.serve(w, httptest.NewRequest("GET", path+"?network="+string(n), nil))
		var env struct {
			Data       json.RawMessage
			Provenance struct {
				Provider, FallbackReason string
				Snapshot                 *elysium.Snapshot
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &env) != nil {
			t.Fatal(mode, w.Body)
		}
		data := string(env.Data)
		if mode == "status" || mode == "balance" || mode == "native" {
			if env.Provenance.Provider != "elysium" || env.Provenance.Snapshot == nil || f.calls != 1 {
				t.Fatal(mode, w.Body)
			}
			if mode == "status" && (strings.Contains(data, "fraction") || strings.Contains(data, "complement") || !strings.Contains(data, "unavailable")) {
				t.Fatal(data)
			}
			if mode == "balance" && !strings.Contains(data, `"total":"20"`) {
				t.Fatal(data)
			}
			if mode == "native" && !strings.Contains(data, `"bestBid":"0.4"`) {
				t.Fatal(data)
			}
		} else {
			if (mode == "fixture" || mode == "mainnet") != (f.calls == 0) || env.Provenance.Provider != "hyperliquid" || env.Provenance.Snapshot != nil || env.Provenance.FallbackReason == "" || strings.Contains(data, "spotPx") || !strings.Contains(data, `"bestBid":"0.1"`) {
				t.Fatal(mode, w.Body)
			}
		}
	}
}

func TestSettlementPreviewBoundaries(t *testing.T) {
	for _, mode := range []string{"active", "scalar", "outside", "question"} {
		w := httptest.NewRecorder()
		a := api{preview: &fakePreview{mode: mode}}
		ok := a.servePreview(context.Background(), w, []string{"api", "markets", "1", "settlement"}, "settlementReporting")
		body := w.Body.String()
		switch mode {
		case "active":
			if !ok || !strings.Contains(body, `"data":null`) || !strings.Contains(body, `"outcomeStatus":1`) {
				t.Fatal(body)
			}
		case "scalar":
			if !ok || !strings.Contains(body, `"fraction":"0.5"`) || !strings.Contains(body, `"complement":"0.5"`) {
				t.Fatal(body)
			}
		default:
			if ok || body != "" {
				t.Fatal("invalid native report leaked", body)
			}
		}
	}
}
