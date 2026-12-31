package main

import (
	"context"
	"encoding/json"
	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Controlled data exists only in this opt-in test binary, never product fixtures.
func TestIntelligenceBrowserHarness(t *testing.T) {
	if os.Getenv("HIP4_INTELLIGENCE_BROWSER") != "1" {
		t.Skip("built GHI browser integration disabled")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var stale atomic.Bool
	var controlledMetadata []byte
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Type, Coin string }
		json.NewDecoder(r.Body).Decode(&req)
		file := "mainnet-outcome-meta.json"
		if req.Type == "l2Book" {
			file = "orderbook-629580.json"
		}
		raw, e := os.ReadFile(filepath.Join("../../experiments/hip4", file))
		if e != nil {
			t.Fatal(e)
		}
		if req.Type == "l2Book" {
			var v map[string]any
			json.Unmarshal(raw, &v)
			v["coin"] = req.Coin
			raw, _ = json.Marshal(v)
		}
		if req.Type == "outcomeMeta" && controlledMetadata != nil {
			raw = controlledMetadata
		}
		w.Write(raw)
	}))
	defer source.Close()
	clients := map[h.Network]*h.Client{}
	for _, n := range []h.Network{h.Mainnet, h.Testnet} {
		c, e := h.NewClient(h.Config{Network: n, BaseURL: source.URL})
		if e != nil {
			t.Fatal(e)
		}
		defer c.CloseIdleConnections()
		clients[n] = c
	}
	var captured h.OutcomeMetadata
	raw, _ := os.ReadFile("../../experiments/hip4/mainnet-outcome-meta.json")
	if e := json.Unmarshal(raw, &captured); e != nil {
		t.Fatal(e)
	}
	for i := range captured.Outcomes {
		if captured.Outcomes[i].ID == 62958 {
			parts := strings.Split(captured.Outcomes[i].Description, "|")
			for j, part := range parts {
				if strings.HasPrefix(part, "time:") {
					parts[j] = "time:" + time.Now().UTC().Add(time.Hour).Format("20060102-1504")
				}
			}
			captured.Outcomes[i].Description = strings.Join(parts, "|")
		}
	}
	controlledMetadata, _ = json.Marshal(captured)
	catalog := catalogue(&h.OutcomeSnapshot{Metadata: captured})
	picked := []market{}
	for _, m := range catalog {
		if m.ID == "62958" {
			picked = append(picked, m)
		}
	}
	for _, m := range catalog {
		if len(m.Questions) > 0 && len(picked) < 4 {
			picked = append(picked, m)
		}
	}
	s := newIntelligence(false)
	s.sourceKind = "controlled_test"
	if e := s.open(t.TempDir()); e != nil {
		t.Fatal(e)
	}
	defer s.close()
	clock := time.Now().Add(-40 * time.Minute)
	s.now = func() time.Time { return clock }
	publish := func(n h.Network, m market, bid, ask string) {
		id, _ := strconv.ParseUint(m.ID, 10, 64)
		enc, _ := h.EncodeOutcome(h.OutcomeID(id), 0)
		o := intelligenceQuote(clock, bid, ask)
		o.Book.Network = n
		o.Book.Coin, _ = enc.Coin()
		if e := s.ingest(n, m, o, true); e != nil {
			t.Fatal(e)
		}
	}
	for _, n := range []h.Network{h.Mainnet, h.Testnet} {
		s.catalogues[n] = catalog
		for _, m := range picked {
			publish(n, m, "0.40", "0.50")
		}
	}
	clock = clock.Add(10 * time.Second)
	for _, n := range []h.Network{h.Mainnet, h.Testnet} {
		for _, m := range picked {
			publish(n, m, "0.50", "0.60")
		}
	}
	clock = time.Now().Add(-30 * time.Second)
	for _, n := range []h.Network{h.Mainnet, h.Testnet} {
		for _, m := range picked {
			publish(n, m, "0.40", "0.50")
		}
	}
	clock = clock.Add(10 * time.Second)
	for _, n := range []h.Network{h.Mainnet, h.Testnet} {
		for _, m := range picked {
			publish(n, m, "0.50", "0.60")
		}
	}
	s.now = time.Now
	feed := &controlledMarketFeed{}
	service := &marketStreamService{root: ctx, stream: feed, slots: make(chan struct{}, 16)}
	ops := newOperations(slog.New(slog.NewTextHandler(io.Discard, nil)))
	a := api{clients: clients, marketStream: service, intelligence: s}
	handler := ops.handler(ctx, a)
	update := func() {
		if stale.Load() {
			return
		}
		for _, n := range []h.Network{h.Mainnet, h.Testnet} {
			for _, m := range picked {
				id, _ := strconv.ParseUint(m.ID, 10, 64)
				enc, _ := h.EncodeOutcome(h.OutcomeID(id), 0)
				o := intelligenceQuote(time.Now(), "0.50", "0.60")
				o.Book.Network = n
				o.Book.Coin, _ = enc.Coin()
				if e := s.ingest(n, m, o, true); e != nil {
					t.Error(e)
				}
			}
		}
		book := controlledBook("0.50")
		book.Levels[0][0].Quantity = "1000"
		book.Levels[1][0].Quantity = "1000"
		feed.publish(book, true)
	}
	update()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				update()
			}
		}
	}()
	defer func() { cancel(); <-done }()
	addr := os.Getenv("HIP4_SSE_API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	listener, e := net.Listen("tcp", addr)
	if e != nil {
		t.Fatal("requires free test API port", e)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__test/stale" {
			stale.Store(r.URL.Query().Get("value") == "true")
			w.Write([]byte("ok"))
			return
		}
		handler.ServeHTTP(w, r)
	}))
	server.Listener = listener
	server.Start()
	defer server.Close()
	commandCtx, stop := context.WithTimeout(ctx, 170*time.Second)
	defer stop()
	cmd := exec.CommandContext(commandCtx, "node", "ghi-browser.mjs")
	cmd.Dir = "../../frontend"
	cmd.Env = os.Environ()
	output, e := cmd.CombinedOutput()
	t.Log(string(output))
	if e != nil {
		t.Fatal(e)
	}
}
