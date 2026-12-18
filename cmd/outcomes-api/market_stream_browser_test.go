package main

import (
	"context"
	"encoding/json"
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
	service := &marketStreamService{root: root, stream: feed, slots: make(chan struct{}, 16)}
	ops := newOperations(slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler := ops.handler(root, api{clients: clients, marketStream: service})
	listener, err := net.Listen("tcp", "127.0.0.1:8080")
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
			feed.publish(controlledBook(hip4.Decimal(price)), r.URL.Query().Get("connected") != "false")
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
	command := exec.CommandContext(ctx, "node", "realtime-network.mjs")
	command.Dir = "../../frontend"
	command.Env = os.Environ()
	output, err := command.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
}
