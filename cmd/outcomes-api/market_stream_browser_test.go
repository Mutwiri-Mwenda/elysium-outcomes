package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/markethistory"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

// Explicitly opt-in: requires the built Next application on port 3000, proxying
// to 8080. This test owns its loopback API listener and never dials upstream.
func TestMarketSSEBrowserHarness(t *testing.T) {
	if os.Getenv("HIP4_SSE_BROWSER") != "1" {
		t.Skip("built Next browser integration disabled")
	}
	root, cancel := context.WithCancel(context.Background())
	defer cancel()
	feed := &controlledMarketFeed{}
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Type string `json:"type"`
			Coin string `json:"coin"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "bad fixture request", 400)
			return
		}
		file := "mainnet-outcome-meta.json"
		if request.Type != "outcomeMeta" && request.Type != "l2Book" {
			http.Error(w, "capture unavailable", 404)
			return
		}
		if request.Type == "l2Book" {
			file = "orderbook-629580.json"
		}
		data, err := os.ReadFile(filepath.Join("../../experiments/hip4", file))
		if err != nil {
			http.Error(w, "fixture unavailable", 404)
			return
		}
		if request.Type == "l2Book" {
			var raw map[string]json.RawMessage
			if json.Unmarshal(data, &raw) != nil {
				http.Error(w, "invalid capture", 500)
				return
			}
			raw["coin"], _ = json.Marshal(request.Coin)
			data, _ = json.Marshal(raw)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	}))
	defer source.Close()
	clients := map[hip4.Network]*hip4.Client{}
	for _, network := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
		client, err := hip4.NewClient(hip4.Config{Network: network, BaseURL: source.URL})
		if err != nil {
			t.Fatal(err)
		}
		defer client.CloseIdleConnections()
		clients[network] = client
	}
	var history *markethistory.Store
	terminal := os.Getenv("HIP4_TERMINAL_BROWSER") == "1"
	if terminal {
		clock := time.Now().Add(-10 * time.Minute)
		liveClock := false
		var err error
		history, err = markethistory.Open(t.TempDir(), "controlled_test", func() time.Time {
			if liveClock {
				return time.Now()
			}
			return clock
		})
		if err != nil {
			t.Fatal(err)
		}
		defer history.Close()
		for i := 0; i < 60; i++ {
			for _, network := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
				for _, encoding := range []hip4.OutcomeEncoding{629580, 629581, 629590} {
					book := controlledBook(hip4.Decimal(fmt.Sprintf("0.%02d", 30+i%15)))
					book.Network = network
					book.Coin, _ = encoding.Coin()
					book.Time = uint64(clock.UnixMilli())
					book.Levels[1] = []hip4.BookLevel{{Price: "0.50", Quantity: "3", OrderCount: 1}, {Price: "0.60", Quantity: "2", OrderCount: 1}}
					if err := history.Record(network, encoding, hip4.MarketObservation{Book: book, ReceivedAt: clock, Fresh: true, Generation: 1, InterestGeneration: 1}); err != nil {
						t.Fatal(err)
					}
				}
			}
			clock = clock.Add(10 * time.Second)
		}
		liveClock = true
	}
	service := &marketStreamService{root: root, history: history, stream: feed, slots: make(chan struct{}, 16)}
	ops := newOperations(slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler := ops.handler(root, api{clients: clients, marketStream: service, history: history})
	listener, err := net.Listen("tcp", func() string {
		if addr := os.Getenv("HIP4_SSE_API_ADDR"); addr != "" {
			return addr
		}
		return "127.0.0.1:8080"
	}())
	if err != nil {
		t.Fatal("test requires a free API port; no process stopped: ", err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__test/update" {
			price := r.URL.Query().Get("price")
			if price != "0.40" && price != "0.50" {
				http.Error(w, "invalid controlled price", 400)
				return
			}
			book := controlledBook(hip4.Decimal(price))
			if terminal {
				book.Levels[0] = []hip4.BookLevel{{Price: hip4.Decimal(price), Quantity: "3", OrderCount: 1}, {Price: "0.30", Quantity: "10", OrderCount: 1}}
				book.Levels[1] = []hip4.BookLevel{{Price: "0.50", Quantity: "3", OrderCount: 1}, {Price: "0.60", Quantity: "2", OrderCount: 1}}
				switch r.URL.Query().Get("shape") {
				case "empty":
					book.Levels = [2][]hip4.BookLevel{}
				case "one-sided":
					book.Levels[1] = nil
				case "crossed":
					book.Levels[0][0].Price = "0.80"
				}
			}
			feed.publish(book, r.URL.Query().Get("connected") != "false")
			w.Write([]byte("ok"))
			return
		}
		handler.ServeHTTP(w, r)
	}))
	server.Listener = listener
	server.Start()
	defer func() { cancel(); server.Close() }()
	ctx, stop := context.WithTimeout(context.Background(), 100*time.Second)
	defer stop()
	script := "realtime-network.mjs"
	if terminal {
		script = "terminal-network.mjs"
	}
	command := exec.CommandContext(ctx, "node", script)
	command.Dir = "../../frontend"
	command.Env = os.Environ()
	output, err := command.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
}

func TestTerminalBrowserHarness(t *testing.T) {
	if os.Getenv("HIP4_TERMINAL_BROWSER") != "1" {
		t.Skip("built terminal browser integration disabled")
	}
	t.Setenv("HIP4_SSE_BROWSER", "1")
	TestMarketSSEBrowserHarness(t)
}
