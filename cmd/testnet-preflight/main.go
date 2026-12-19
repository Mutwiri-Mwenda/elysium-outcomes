// Command testnet-preflight observes the fixed pending plan without opening a journal.
package main

import (
	"context"
	"encoding/json"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/hyperliquid"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"log"
	"os"
	"time"
)

func main() {
	p, e := hyperliquid.LoadTestnetPlan("config/native-testnet.pending.json")
	if e != nil || p.Approved || p != hyperliquid.PendingTestnetPlan() {
		log.Fatal("expected unchanged pending plan")
	}
	c, e := hip4.NewClient(hip4.Config{Network: hip4.Testnet})
	if e != nil {
		log.Fatal("client unavailable")
	}
	defer c.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	o, e := (&hyperliquid.TestnetSourceClient{Client: c}).Observe(ctx, p)
	journal := "unknown"
	if f, err := os.Lstat(".local/testnet-journal/testnet.jsonl"); os.IsNotExist(err) {
		journal = "absent in this checkout"
	} else if err == nil && f.Mode().IsRegular() {
		journal = "present: review locally before proceeding"
	}
	var available any
	if e == nil {
		available = string(o.AvailableUSDC)
	} else {
		if balances, err := c.SpotBalances(ctx, hip4.Address(p.Owner)); err == nil {
			count := 0
			for _, b := range balances.Balances {
				if b.Coin != "USDC" {
					continue
				}
				count++
				token, ok := b.Token.Get()
				if v, err := b.Total.Sub(b.Hold); err == nil && ok && token == 0 {
					available = string(v)
				}
			}
			if count != 1 {
				available = nil
			}
		}
		if o.BookTime == 0 {
			enc, _ := hip4.EncodeOutcome(11074, hip4.Side1)
			if book, err := c.OutcomeOrderBook(ctx, enc); err == nil && book != nil {
				o.BookTime = book.Time
				if len(book.Asks()) > 0 {
					o.BestAsk = book.Asks()[0].Price
				}
			}
		}
	}
	cross := "unknown"
	if cmp, err := o.BestAsk.Cmp(p.Price); err == nil {
		if cmp <= 0 {
			cross = "would cross"
		} else {
			cross = "below observed ask"
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"checkedAt": time.Now().UTC(), "approval": p.ID, "approved": false, "journal": journal, "marketVerified": o.MarketVerified, "rulesVerified": o.RulesVerified, "bookTime": o.BookTime, "bestAsk": string(o.BestAsk), "role": o.Role, "accountMode": o.AccountMode, "availableUSDC": available, "complete": e == nil, "limit": cross, "pinnedGridValid": hyperliquid.ValidateOutcomeGrid(p.Price, p.Quantity) == nil}); err != nil {
		log.Fatal(err)
	}
	if e != nil || !o.MarketVerified || !o.RulesVerified {
		os.Exit(1)
	}
}
