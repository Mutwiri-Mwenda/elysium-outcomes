// observe performs one bounded metadata read and one selected book read per
// official Hyperliquid network, through the existing weighted SDK pipeline.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"os"
	"time"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: observe output.json")
		os.Exit(2)
	}
	records := []map[string]any{}
	for _, network := range []hip4.Network{hip4.Testnet, hip4.Mainnet} {
		policy := hip4.DefaultRetryPolicy()
		policy.MaxAttempts = 1
		client, err := hip4.NewClient(hip4.Config{Network: network, RetryPolicy: &policy})
		if err != nil {
			panic(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		record := map[string]any{"network": network, "endpoint": client.BaseURL() + "/info", "observedAt": time.Now().UTC().Format(time.RFC3339Nano), "request": map[string]string{"type": "outcomeMeta"}}
		snapshot, err := client.OutcomeMeta(ctx)
		cancel()
		if err != nil {
			record["error"] = err.Error()
		} else {
			record["response"] = snapshot.RawJSON()
			if len(snapshot.Metadata.Outcomes) > 0 {
				id := snapshot.Metadata.Outcomes[0].ID
				encoding, err := hip4.EncodeOutcome(id, hip4.Side0)
				if err != nil {
					panic(err)
				}
				coin, err := encoding.Coin()
				if err != nil {
					panic(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				book, err := client.OutcomeOrderBook(ctx, encoding)
				cancel()
				bookRecord := map[string]any{"network": network, "endpoint": client.BaseURL() + "/info", "observedAt": time.Now().UTC().Format(time.RFC3339Nano), "request": map[string]any{"type": "l2Book", "coin": coin}}
				if err != nil {
					bookRecord["error"] = err.Error()
				} else {
					bookRecord["response"] = book
				}
				records = append(records, bookRecord)
			}
		}
		records = append(records, record)
		client.CloseIdleConnections()
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile(os.Args[1], data, 0600); err != nil {
		panic(err)
	}
}
