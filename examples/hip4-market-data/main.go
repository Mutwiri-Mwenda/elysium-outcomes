// Run from the repository root with go run ./examples/hip4-market-data.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

const account hip4.Address = "0x0334d8effe13d4a3e3b2e0b15b0c458fa69e428a"

func main() {
	if err := run(os.Stdout, filepath.Join("experiments", "hip4")); err != nil {
		log.Fatal(err)
	}
}

func fixtureClient(root string, network hip4.Network, files map[string]string) (*hip4.Client, func(), error) {
	fixtures := make(map[string][]byte)
	for request, file := range files {
		body, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			return nil, nil, err
		}
		fixtures[request] = body
	}
	limiter, err := hip4.NewRateLimiter(hip4.DefaultRateLimitConfig())
	if err != nil {
		return nil, nil, err
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Type    string         `json:"type"`
			Coin    hip4.Coin      `json:"coin"`
			Outcome hip4.OutcomeID `json:"outcome"`
			User    hip4.Address   `json:"user"`
		}
		if r.Method != http.MethodPost || r.URL.Path != "/info" ||
			json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		key := request.Type
		switch request.Type {
		case hip4.OperationL2Book:
			key += " " + string(request.Coin)
		case hip4.OperationSettledOutcome:
			key += fmt.Sprintf(" %d", request.Outcome)
		case hip4.OperationSpotClearinghouseState:
			key += " " + string(request.User)
		}
		if body, ok := fixtures[key]; ok {
			_, _ = w.Write(body)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	client, err := hip4.NewClient(hip4.Config{Network: network, BaseURL: server.URL, RateLimiter: limiter})
	return client, server.Close, err
}

func run(out io.Writer, fixtures string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mainnet, closeMainnet, err := fixtureClient(fixtures, hip4.Mainnet, map[string]string{
		"outcomeMeta":    "mainnet-outcome-meta.json",
		"l2Book #629580": "orderbook-629580.json",
		"l2Book #629581": "orderbook-629581.json",
		"spotClearinghouseState " + string(account): "balances/" + string(account) + ".json",
		"settledOutcome 29900":                      "settlements/mainnet-29900.json",
	})
	if closeMainnet != nil {
		defer closeMainnet()
	}
	if err != nil {
		return err
	}
	snapshot, err := mainnet.OutcomeMeta(ctx)
	if err != nil {
		return err
	}
	outcome, ok := snapshot.FindOutcome(62958)
	if !ok {
		return errors.New("outcome 62958 is absent from the mainnet fixture")
	}
	fmt.Fprintln(out, "Historical Hyperliquid HTTP observations without cryptographic authentication")
	for _, side := range []hip4.SideIndex{hip4.Side0, hip4.Side1} {
		spec, ok := outcome.Side(side)
		if !ok {
			return fmt.Errorf("missing side %d", side)
		}
		encoding, err := hip4.EncodeOutcome(outcome.ID, side)
		if err != nil {
			return err
		}
		book, err := mainnet.OutcomeOrderBook(ctx, encoding)
		if err != nil {
			return err
		}
		if book == nil {
			return fmt.Errorf("missing book fixture for encoding %d", encoding)
		}
		fmt.Fprintf(out, "%s %q %s at %d, %d bids and %d asks\n", book.Network, spec.Name, book.Coin, book.Time, len(book.Bids()), len(book.Asks()))
		mid, err := book.Midpoint()
		if err != nil {
			return err
		}
		spread, err := book.AbsoluteSpread()
		if err != nil {
			return err
		}
		relative, err := book.RelativeSpread(6, hip4.RoundHalfEven)
		if err != nil {
			return err
		}
		bidDepth, err := book.Depth(hip4.BookBid)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "  midpoint=%s spread=%s relative=%s bid quantity=%s bid notional=%s\n",
			mid, spread, relative, bidDepth.Quantity, bidDepth.Notional)

	}
	balances, err := mainnet.SpotBalances(ctx, account)
	if err != nil {
		return err
	}
	for _, balance := range balances.Balances {
		if id, side, ok := balance.OutcomeSide(); ok {
			difference, err := balance.TotalLessHold()
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s balance %s outcome=%d side=%d total=%s held=%s total less hold=%s\n",
				balances.Network, balance.Coin, id, side, balance.Total, balance.Hold, difference)
		}
	}
	report, err := mainnet.OutcomeSettlement(ctx, 29900)
	if err != nil {
		return err
	}
	if report == nil {
		return errors.New("missing mainnet settlement fixture")
	}
	complement, err := report.Report.SettleFraction.Complement()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s settlement %d fraction=%s complement=%s\n",
		report.Network, report.Report.Spec.ID, report.Report.SettleFraction, complement)

	testnet, closeTestnet, err := fixtureClient(fixtures, hip4.Testnet, map[string]string{
		"settledOutcome 17209": "settlements/testnet-17209.json",
	})
	if closeTestnet != nil {
		defer closeTestnet()
	}
	if err != nil {
		return err
	}
	absent, err := testnet.OutcomeSettlement(ctx, 17209)
	if err != nil {
		return err
	}
	if absent != nil {
		return errors.New("expected absent testnet settlement fixture")
	}
	fmt.Fprintln(out, "testnet settlement 17209 absent, lifecycle unknown")
	captured, err := os.ReadFile(filepath.Join(fixtures, "trades-14911.json"))
	if err != nil {
		return err
	}
	var trades []hip4.OutcomeTrade
	if err := json.Unmarshal(captured, &trades); err != nil {
		return err
	}
	if len(trades) == 0 {
		return errors.New("expected a populated historical trade fixture")
	}
	notional, err := trades[0].Notional()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "mainnet offline trades=%d first coin=%s first notional=%s\n", len(trades), trades[0].Coin, notional)
	fmt.Fprintln(out, "Recent trades unavailable pending verified rate-limit admission")
	return nil
}
