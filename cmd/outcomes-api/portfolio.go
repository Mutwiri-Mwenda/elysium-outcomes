package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

// Live EL1Read account pages remain gated until populated observations verify
// coverage. These two independent requests never touch the execution journal.
func (a api) accountActivity(ctx context.Context, w http.ResponseWriter, c *h.Client, n h.Network, owner h.Address, kind string) {
	if owner.Validate() != nil || c.Network() != n {
		apiError(w, 400, "Invalid account or network")
		return
	}
	if a.fixture {
		apiError(w, 404, "Activity was not captured")
		return
	}
	rows := []map[string]any{}
	count := 0
	switch kind {
	case "orders":
		orders, e := c.NativeOpenOrders(ctx, owner)
		if e != nil || orders == nil {
			apiError(w, 502, "Orders unavailable")
			return
		}
		count = len(orders)
		for _, o := range orders {
			if _, _, err := h.DecodeOutcomeCoin(o.Coin); err != nil {
				continue
			}
			rows = append(rows, map[string]any{"coin": o.Coin, "side": o.Side, "price": o.Price, "quantity": o.Remaining, "orderId": strconv.FormatUint(o.ID, 10), "time": strconv.FormatUint(o.Time, 10)})
		}
	case "fills":
		fills, e := c.NativeUserFills(ctx, owner)
		if e != nil || fills == nil {
			apiError(w, 502, "Fills unavailable")
			return
		}
		count = len(fills)
		for _, f := range fills {
			if _, _, err := h.DecodeOutcomeCoin(f.Coin); err != nil {
				continue
			}
			row := map[string]any{"coin": f.Coin, "side": f.Side, "price": f.Price, "quantity": f.Quantity, "orderId": strconv.FormatUint(f.OrderID, 10), "tradeId": strconv.FormatUint(f.TradeID, 10), "time": strconv.FormatUint(f.Time, 10), "fee": f.Fee, "feeToken": f.FeeToken}
			if start, ok := f.StartPosition.Get(); ok {
				row["start"] = start
			}
			if closed, ok := f.ClosedPnL.Get(); ok {
				row["closed"] = closed
			}
			rows = append(rows, row)
		}
	default:
		apiError(w, 404, "Unknown activity")
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"owner": owner, "network": n, "mode": "upstream", "observedAt": time.Now().UTC(),
		"provenance": map[string]any{"provider": "hyperliquid", "kind": "http_observation", "sourceTimestamp": nil, "fallbackReason": "Populated EL1Read account pages remain unverified."},
		"data":       map[string]any{"owner": owner, "kind": kind, "sourceCount": count, "rows": rows},
	})
}
