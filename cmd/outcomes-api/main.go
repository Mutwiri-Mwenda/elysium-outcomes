// outcomes-api serves a read-only, exact-text application boundary over hip4.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/capabilities"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type market struct {
	ID          string                   `json:"id"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Sides       []string                 `json:"sides"`
	Quote       hip4.Optional[hip4.Coin] `json:"quote,omitzero"`
	Groups      []string                 `json:"groups"`
	Category    string                   `json:"category"`
}
type api struct {
	clients map[hip4.Network]*hip4.Client
	fixture bool
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	mode := flag.String("mode", "fixture", "fixture or upstream")
	root := flag.String("fixtures", "experiments/hip4", "capture directory")
	flag.Parse()
	if *mode != "fixture" && *mode != "upstream" {
		return fmt.Errorf("invalid mode")
	}
	a := api{clients: map[hip4.Network]*hip4.Client{}, fixture: *mode == "fixture"}
	for _, network := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
		cfg := hip4.Config{Network: network}
		if a.fixture {
			network := network
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Type    string `json:"type"`
					Coin    string `json:"coin"`
					User    string `json:"user"`
					Outcome uint64 `json:"outcome"`
				}
				if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
					http.Error(w, "invalid request", 400)
					return
				}
				file := ""
				switch req.Type {
				case "outcomeMeta":
					file = string(network) + "-outcome-meta.json"
				case "l2Book":
					if network == hip4.Mainnet && (req.Coin == "#629580" || req.Coin == "#629581") {
						file = "orderbook-" + strings.TrimPrefix(req.Coin, "#") + ".json"
					}
				case "spotClearinghouseState":
					if network == hip4.Mainnet {
						file = "balances/" + req.User + ".json"
					}
				case "settledOutcome":
					file = fmt.Sprintf("settlements/%s-%d.json", network, req.Outcome)
				}
				if file == "" {
					http.Error(w, "capture unavailable", 404)
					return
				}
				body, err := os.ReadFile(filepath.Join(*root, file))
				if err != nil {
					http.Error(w, "capture unavailable", 404)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write(body)
			}))
			defer server.Close()
			cfg.BaseURL = server.URL
		}
		client, err := hip4.NewClient(cfg)
		if err != nil {
			return err
		}
		defer client.CloseIdleConnections()
		a.clients[network] = client
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(logger)
	ops := newOperations(logger)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Addr: *addr, Handler: ops.handler(ctx, a), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	logger.Info("application_started", "mode", *mode, "address", *addr, "capability_version", capabilities.Version)
	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_failed")
			return err
		}
	case <-ctx.Done():
		ops.ready.Store(false)
		drain, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			logger.Error("shutdown_timeout")
			server.Close()
			return err
		}
	}
	return nil
}
func (a api) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" {
		http.Error(w, `{"error":"GET required"}`, 405)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	network := hip4.Network(r.URL.Query().Get("network"))
	if network == "" {
		network = hip4.Mainnet
	}
	client, ok := a.clients[network]
	if !ok {
		http.Error(w, `{"error":"invalid network"}`, 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	envelope := map[string]any{"network": network, "mode": "upstream", "observedAt": time.Now().UTC().Format(time.RFC3339), "data": nil}
	if a.fixture {
		envelope["mode"] = "fixture"
		envelope["observedAt"] = nil
	}
	fail := func(err error) {
		w.WriteHeader(502)
		json.NewEncoder(w).Encode(map[string]any{"error": "Source data unavailable", "network": network, "mode": envelope["mode"]})
		slog.Error("source_read_failed", "error_type", fmt.Sprintf("%T", err), "provider", "hyperliquid", "network", network, "request_id", r.Context().Value(requestIDKey{}))
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 2 && parts[1] == "status" {
		envelope["data"] = map[string]string{"execution": "disabled"}
	} else if len(parts) == 2 && parts[1] == "capabilities" {
		envelope["data"] = capabilities.ForNetwork(network)
	} else if len(parts) == 2 && parts[1] == "markets" {
		snapshot, err := client.OutcomeMeta(ctx)
		if err != nil {
			fail(err)
			return
		}
		items := []market{}
		for _, o := range snapshot.Metadata.Outcomes {
			groups := []string{}
			for _, link := range snapshot.QuestionLinks(o.ID) {
				if q, ok := snapshot.FindQuestion(link.Question); ok {
					groups = append(groups, q.Name+" · "+strconv.FormatUint(uint64(q.ID), 10))
				}
			}
			category := "Other"
			if strings.Contains(o.Description, "perp:") || strings.Contains(o.Description, "class:price") {
				category = "Crypto"
			}
			if strings.Contains(o.Name, "sports") {
				category = "Sports"
			}
			items = append(items, market{strconv.FormatUint(uint64(o.ID), 10), o.Name, o.Description, []string{o.SideSpecs[0].Name, o.SideSpecs[1].Name}, o.QuoteToken, groups, category})
		}
		envelope["data"] = items
	} else if len(parts) == 3 && parts[1] == "balances" {
		address := hip4.Address(parts[2])
		if address.Validate() != nil {
			http.Error(w, `{"error":"invalid address"}`, 400)
			return
		}
		balances, err := client.SpotBalances(ctx, address)
		if err != nil {
			fail(err)
			return
		}
		rows := []map[string]any{}
		for _, b := range balances.Balances {
			row := map[string]any{"coin": b.Coin, "total": b.Total, "hold": b.Hold, "entryNotional": b.EntryNotional}
			if !b.Token.IsZero() {
				if token, ok := b.Token.Get(); ok {
					row["token"] = strconv.FormatUint(uint64(token), 10)
				} else {
					row["token"] = nil
				}
			}
			if id, side, ok := b.OutcomeSide(); ok {
				row["outcome"] = strconv.FormatUint(uint64(id), 10)
				row["side"] = strconv.Itoa(int(side))
			}
			rows = append(rows, row)
		}
		envelope["data"] = rows
	} else if (len(parts) == 4 || len(parts) == 5) && parts[1] == "markets" {
		id, err := strconv.ParseUint(parts[2], 10, 64)
		if err != nil || strconv.FormatUint(id, 10) != parts[2] {
			http.Error(w, `{"error":"invalid identifier"}`, 400)
			return
		}
		if parts[3] == "settlement" && len(parts) == 4 {
			report, err := client.OutcomeSettlement(ctx, hip4.OutcomeID(id))
			if err != nil {
				fail(err)
				return
			}
			if report != nil {
				complement, err := report.Report.SettleFraction.Complement()
				if err != nil {
					fail(err)
					return
				}
				envelope["data"] = map[string]any{"id": parts[2], "name": report.Report.Spec.Name, "description": report.Report.Spec.Description, "fraction": report.Report.SettleFraction, "complement": complement, "details": report.Report.Details, "authentication": "HTTP observation"}
			}
		} else if parts[3] == "book" && len(parts) == 5 {
			side, err := strconv.ParseUint(parts[4], 10, 8)
			if err != nil || side > 1 || strconv.FormatUint(side, 10) != parts[4] {
				http.Error(w, `{"error":"invalid side"}`, 400)
				return
			}
			encoding, err := hip4.EncodeOutcome(hip4.OutcomeID(id), hip4.SideIndex(side))
			if err != nil {
				fail(err)
				return
			}
			book, err := client.OutcomeOrderBook(ctx, encoding)
			if err != nil {
				fail(err)
				return
			}
			if book != nil {
				level := func(rows []hip4.BookLevel) []map[string]string {
					out := []map[string]string{}
					for _, l := range rows {
						out = append(out, map[string]string{"price": l.Price.String(), "quantity": l.Quantity.String(), "orders": strconv.FormatUint(l.OrderCount, 10)})
					}
					return out
				}
				data := map[string]any{"coin": book.Coin, "time": strconv.FormatUint(book.Time, 10), "bids": level(book.Bids()), "asks": level(book.Asks())}
				if v, e := book.BestBid(); e == nil {
					data["bestBid"] = v.Price
				}
				if v, e := book.BestAsk(); e == nil {
					data["bestAsk"] = v.Price
				}
				if v, e := book.Midpoint(); e == nil {
					data["midpoint"] = v
				}
				if v, e := book.AbsoluteSpread(); e == nil {
					data["spread"] = v
				}
				if v, e := book.RelativeSpread(6, hip4.RoundHalfEven); e == nil {
					data["relativeSpread"] = v
				}
				if v, e := book.Depth(hip4.BookBid); e == nil {
					data["bidDepth"] = v.Quantity
					data["bidNotional"] = v.Notional
				}
				envelope["data"] = data
			}
		} else {
			http.NotFound(w, r)
			return
		}
	} else {
		http.NotFound(w, r)
		return
	}
	// Retrieval time stays with the observation when the response is cached.
	if !a.fixture {
		envelope["observedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	provenance := map[string]any{"provider": "hyperliquid", "kind": "http_observation", "sourceTimestamp": nil}
	if a.fixture {
		provenance["kind"] = "historical_fixture"
	}
	if len(parts) == 2 && (parts[1] == "status" || parts[1] == "capabilities") {
		provenance["provider"] = "application"
		provenance["kind"] = "application_policy"
	}
	if data, ok := envelope["data"].(map[string]any); ok {
		if stamp, ok := data["time"]; ok {
			provenance["sourceTimestamp"] = stamp
		}
	}
	envelope["provenance"] = provenance
	json.NewEncoder(w).Encode(envelope)
}
