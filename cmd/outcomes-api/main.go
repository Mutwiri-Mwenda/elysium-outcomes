// outcomes-api serves a read-only, exact-text application boundary over hip4.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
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
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/hyperliquid"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/markethistory"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type market struct {
	Underlying         *referenceAsset             `json:"underlying,omitempty"`
	ResolutionDeadline string                      `json:"resolutionDeadline,omitempty"`
	FeeScale           hip4.Optional[hip4.Decimal] `json:"feeScale,omitzero"`
	DeployerFeeScale   hip4.Optional[hip4.Decimal] `json:"deployerFeeScale,omitzero"`
	Questions          []questionRef               `json:"questions"`
	Status             string                      `json:"status"`
	Catalyst           *catalyst                   `json:"catalyst,omitempty"`
	ID                 string                      `json:"id"`
	Name               string                      `json:"name"`
	Description        string                      `json:"description"`
	Sides              []string                    `json:"sides"`
	Quote              hip4.Optional[hip4.Coin]    `json:"quote,omitzero"`
	Groups             []string                    `json:"groups"`
	Category           string                      `json:"category"`
}
type api struct {
	preview            previewReader
	pulse              *pulseFeed
	gecko              *geckoClient
	activityEnabled    bool
	intelligence       *intelligenceService
	nativeHistoryCache *readCache
	history            *markethistory.Store
	marketStream       *marketStreamService
	testnet            *testnetAPI
	clients            map[hip4.Network]*hip4.Client
	fixture            bool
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
	planPath := flag.String("testnet-plan", "", "local bounded testnet approval file; default is unapproved")
	journalDir := flag.String("testnet-journal", ".local/testnet-journal", "private durable native testnet journal")
	historyDir := flag.String("history-dir", ".local/market-history", "private bounded quote-history directory")
	intelligenceDir := flag.String("intelligence-dir", ".local/intelligence", "private bounded signal ledger")
	flag.Parse()
	public := productionBuild || os.Getenv("PORT") != ""
	if public {
		if flag.NArg() != 0 || flag.NFlag() != 0 {
			return fmt.Errorf("public service rejects CLI overrides")
		}
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 || strconv.Itoa(int(n)) != port {
			return fmt.Errorf("invalid PORT")
		}
		*addr = "0.0.0.0:" + port
		*mode = "upstream"
		*historyDir = "/data/history"
		*intelligenceDir = "/data/signals"
	} else if host, _, e := net.SplitHostPort(*addr); e != nil || host != "127.0.0.1" {
		return fmt.Errorf("local mode requires IPv4 loopback")
	}
	if *mode != "fixture" && *mode != "upstream" {
		return fmt.Errorf("invalid mode")
	}
	var history *markethistory.Store
	if *mode == "upstream" {
		var err error
		history, err = markethistory.Open(*historyDir, "kataret_recorded", nil)
		if err != nil {
			return fmt.Errorf("open quote history: %w", err)
		}
		defer history.Close()
	}
	a := api{activityEnabled: *mode == "upstream", history: history, clients: map[hip4.Network]*hip4.Client{}, fixture: *mode == "fixture"}
	if *mode == "upstream" {
		reader, e := elysium.New(hip4.Testnet)
		if e != nil {
			return e
		}
		a.preview = reader
	}
	// Rebalance the existing 1000-unit aggregate allowance, not a second budget:
	// NativeUserFills reserves 121 per attempt. Keep sustained + burst at 1000.
	sharedConfig := hip4.DefaultRateLimitConfig()
	sharedConfig.WeightPerMinute = 879
	sharedConfig.BurstWeight = 121
	sharedReads, err := hip4.NewRateLimiter(sharedConfig)
	if err != nil {
		return err
	}
	for _, network := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
		cfg := hip4.Config{Network: network, RateLimiter: sharedReads}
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
	if !public {
		plan, err := hyperliquid.LoadTestnetPlan(*planPath)
		if err != nil {
			return err
		}
		if plan.Approved && *addr != "127.0.0.1:8080" {
			return fmt.Errorf("approved testnet session requires the fixed loopback application")
		}
		nativeClient, err := hip4.NewClient(hip4.Config{Network: hip4.Testnet, RateLimiter: sharedReads})
		if err != nil {
			return err
		}
		defer nativeClient.CloseIdleConnections()
		journal, err := execution.OpenTestnetJournal(*journalDir)
		if err != nil {
			return err
		}
		defer journal.Close()
		session, err := hyperliquid.NewTestnetSession(plan, journal, &hyperliquid.TestnetSourceClient{Client: nativeClient})
		if err != nil {
			return err
		}
		a.testnet, err = newTestnetAPI(session)
		if err != nil {
			return err
		}
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	a.intelligence = newIntelligence(a.fixture)
	a.intelligence.thresholds, err = configuredThresholds()
	if err != nil {
		return err
	}
	if !a.fixture {
		if err := a.intelligence.open(*intelligenceDir); err != nil {
			a.intelligence.close()
			return err
		}
		defer a.intelligence.close()
	}
	if !public {
		a.intelligence.provider = configuredResearchProvider()
	}
	if !a.fixture {
		a.pulse = &pulseFeed{client: a.clients[hip4.Mainnet], cache: newReadCache()}
		a.gecko = newGecko(os.Getenv("COINGECKO_API_KEY"))
	}
	app := newApplication(a)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	var handler http.Handler = app
	if public {
		handler = publicReads(app)
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Printf("outcomes API %s mode on %s", *mode, *addr)
	return serveHTTP(ctx, server, listener, app)
}
func (a api) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" {
		apiError(w, 405, "GET required")
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		apiError(w, 404, "Not found")
		return
	}
	network := hip4.Network(r.URL.Query().Get("network"))
	if network == "" {
		network = hip4.Mainnet
	}
	client, ok := a.clients[network]
	if !ok {
		apiError(w, 400, "Invalid network")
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
	if len(parts) == 4 && parts[1] == "balances" && (parts[3] == "orders" || parts[3] == "fills") {
		a.accountActivity(ctx, w, client, network, hip4.Address(parts[2]), parts[3])
		return
	}
	var selectedRead *capabilities.ReadSelection
	operation := ""
	if len(parts) >= 2 {
		switch parts[1] {
		case "balances":
			operation = "accountBalances"
			if len(parts) == 5 {
				operation = "outcomeBalances"
			}
		case "markets":
			operation = "marketDiscovery"
			if len(parts) >= 4 {
				switch parts[3] {
				case "activity":
					operation = "marketActivity"
				case "book":
					operation = "orderBooks"
				case "settlement":
					operation = "settlementReporting"
				default:
					operation = ""
				}
			}
		}
	}
	if operation != "" {
		selection, err := capabilities.ReadPolicy(network, operation)
		if err != nil || selection.Provider != "hyperliquid" {
			apiError(w, 503, "No verified read adapter available")
			return
		}
		selectedRead = &selection
		if !a.fixture && a.preview != nil && capabilities.PreferNative(network, operation) {
			if a.servePreview(ctx, w, parts, operation) {
				return
			}
			selectedRead.FallbackReason = "Elysium preview unavailable, incomplete, invalid or stale."
		}
	}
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
		items := catalogue(snapshot)
		envelope["data"] = items
	} else if (len(parts) == 3 || len(parts) == 5) && parts[1] == "balances" {
		address := hip4.Address(parts[2])
		if address.Validate() != nil {
			apiError(w, 400, "Invalid address")
			return
		}
		var target hip4.OutcomeToken
		if len(parts) == 5 {
			enc, e := parseSide(parts[3], parts[4])
			if e != nil {
				apiError(w, 400, "Invalid outcome side")
				return
			}
			target, _ = enc.Token()
		}
		envelope["owner"] = address
		balances, err := client.SpotBalances(ctx, address)
		if err != nil {
			fail(err)
			return
		}
		rows := []map[string]any{}
		for _, b := range balances.Balances {
			if target != "" && string(b.Coin) != string(target) {
				continue
			}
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
			apiError(w, 400, "Invalid identifier")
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
		} else if parts[3] == "activity" && len(parts) == 5 {
			if a.fixture || !a.activityEnabled {
				apiError(w, 404, "Activity unavailable")
				return
			}
			if parts[4] != "0" && parts[4] != "1" {
				apiError(w, 400, "Invalid side")
				return
			}
			enc, e := hip4.EncodeOutcome(hip4.OutcomeID(id), hip4.SideIndex(parts[4][0]-'0'))
			if e != nil {
				apiError(w, 400, "Invalid outcome")
				return
			}
			data, e := activityData(ctx, network, enc)
			if e == hip4ActivityBusy {
				w.Header().Set("Retry-After", "12")
				apiError(w, 429, "Activity capacity reached")
				return
			}
			if e != nil {
				fail(e)
				return
			}
			envelope["data"] = data
		} else if parts[3] == "book" && len(parts) == 5 {
			side, err := strconv.ParseUint(parts[4], 10, 8)
			if err != nil || side > 1 || (parts[4] != "0" && parts[4] != "1") {
				apiError(w, 400, "Invalid side")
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
				envelope["data"] = bookData(*book)
			}
		} else {
			apiError(w, 404, "Not found")
			return
		}
	} else {
		apiError(w, 404, "Not found")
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
	if operation == "marketActivity" {
		provenance["kind"] = "websocket_observation"
	}
	if selectedRead != nil {
		provenance["fallbackReason"] = selectedRead.FallbackReason
	}
	envelope["provenance"] = provenance
	json.NewEncoder(w).Encode(envelope)
}
