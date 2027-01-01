package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

// Live EL1Read account pages remain gated until populated observations verify
// coverage. These independent requests never touch the execution journal.
func (a api) accountActivity(ctx context.Context, w http.ResponseWriter, c *h.Client, n h.Network, owner h.Address, kind string, q url.Values) {
	if owner.Validate() != nil || c.Network() != n {
		apiError(w, 400, "Invalid account or network")
		return
	}
	if a.fixture {
		apiError(w, 404, "Activity was not captured")
		return
	}
	data := map[string]any{"owner": owner, "kind": kind}
	observed := time.Now().UTC()
	provenance := map[string]any{"provider": "hyperliquid", "kind": "http_observation", "sourceTimestamp": nil}
	rows := []map[string]any{}
	count := 0
	switch kind {
	case "profile":
		role, err := c.NativeAccountRole(ctx, owner)
		if err != nil {
			apiError(w, 502, "Role unavailable")
			return
		}
		data["role"] = role
		if supportedRole(role) {
			if mode, err := c.NativeAccountAbstraction(ctx, owner); err == nil && mode != "" {
				data["abstraction"] = mode
			}
		}
	case "terms":
		rates, feeErr := c.NativeFees(ctx, owner)
		referral, refErr := c.NativeReferral(ctx, owner)
		if feeErr != nil && refErr != nil {
			apiError(w, 502, "Terms unavailable")
			return
		}
		data["fees"] = rates
		data["referral"] = referral
	case "link":
		reader, ok := a.preview.(interface {
			AccountLink(context.Context, h.Address) (elysium.RegistryLink, elysium.Snapshot, error)
		})
		emitter := h.Address(q.Get("emitter"))
		if n != h.Testnet || !ok {
			apiError(w, 404, "Registry unavailable")
			return
		}
		if emitter.Validate() != nil || len(q["emitter"]) != 1 || emitter == zeroAccount {
			apiError(w, 400, "Invalid emitter")
			return
		}
		link, snap, err := reader.AccountLink(ctx, emitter)
		if err != nil || !snap.Fresh(time.Now()) || link.Emitter != emitter || link.Core.Validate() != nil {
			apiError(w, 502, "Link unavailable")
			return
		}
		status := "different"
		if link.Core == zeroAccount {
			status = "empty"
		} else if strings.EqualFold(string(link.Core), string(owner)) {
			status = "match"
		}
		data["registry"] = link
		data["status"] = status
		observed = snap.ObservedAt
		provenance = map[string]any{"provider": "elysium", "kind": "sequencer_attested", "snapshot": snap, "sourceTimestamp": strconv.FormatUint(snap.TimeMS, 10)}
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
	case "fills", "history":
		var fills []h.NativeFill
		var e error
		if kind == "history" {
			start, end, remaining, ok := historyRange(q, uint64(observed.UnixMilli()))
			if !ok {
				apiError(w, 400, "Invalid history window")
				return
			}
			fills, e = c.NativeUserFillsByTime(ctx, owner, start, end)
			if e == nil && fills != nil {
				data["end"] = strconv.FormatUint(end, 10)
				data["start"] = strconv.FormatUint(start, 10)
				fills = historyPage(fills, start, end, remaining, data)
			}
		} else {
			fills, e = c.NativeUserFills(ctx, owner)
		}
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
			if builder, ok := f.BuilderFee.Get(); ok {
				row["builderFee"] = builder
			}
			if crossed, ok := f.Crossed.Get(); ok {
				row["crossed"] = crossed
			}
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
	if kind == "orders" || kind == "fills" || kind == "history" {
		provenance["fallbackReason"] = "Populated EL1Read account pages remain unverified."
		data["sourceCount"] = count
		data["rows"] = rows
	}
	json.NewEncoder(w).Encode(map[string]any{"owner": owner, "network": n, "mode": "upstream", "observedAt": observed, "provenance": provenance, "data": data})
}

const zeroAccount = "0x0000000000000000000000000000000000000000"

func supportedRole(role string) bool { return role == "user" || role == "subAccount" }

func historyRange(q url.Values, now uint64) (uint64, uint64, int, bool) {
	if !q.Has("start") && !q.Has("end") && !q.Has("remaining") {
		return 0, now, 10000, true
	}
	parse := func(k string) uint64 {
		s := q.Get(k)
		n, e := strconv.ParseUint(s, 10, 64)
		if e != nil || len(q[k]) != 1 || strconv.FormatUint(n, 10) != s {
			return 0
		}
		return n
	}
	start, end, left := parse("start"), parse("end"), parse("remaining")
	return start, end, int(left), start > 0 && start <= end && end <= now && left > 0 && left < 10000
}

// Pages are ascending and inclusive. Defer the entire final millisecond
// on a full page, even when it contains only non-outcome trades.
func historyPage(rows []h.NativeFill, start, end uint64, left int, data map[string]any) []h.NativeFill {
	prev := start
	for _, f := range rows {
		if f.Time == 0 || f.Time < prev || f.Time > end {
			return nil
		}
		prev = f.Time
	}
	// Time-range queries can also stop after 500 distinct blocks.
	if len(rows) >= 500 {
		i := len(rows)
		for i > 0 && rows[i-1].Time == prev {
			i--
		}
		if i == 0 {
			if len(rows) == 2000 {
				data["limited"] = true
			}
		} else if i < left {
			data["next"] = strconv.FormatUint(prev, 10)
			rows = rows[:i]
		}
	}
	if len(rows) >= left {
		data["limited"] = true
		rows = rows[:left]
	}
	return rows
}
