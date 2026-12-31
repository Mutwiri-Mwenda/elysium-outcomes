package main

import (
	"context"
	"encoding/json"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/elysium"
	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"net/http"
	"strconv"
	"time"
)

type previewReader interface {
	L2Book(context.Context, h.OutcomeEncoding) (elysium.Book, elysium.Snapshot, error)
	OutcomeStatus(context.Context, h.OutcomeID) (elysium.Status, elysium.Snapshot, error)
	SpotBalance(context.Context, h.Address, h.OutcomeEncoding) (h.SpotBalance, elysium.Snapshot, error)
}

func parseSide(id, side string) (h.OutcomeEncoding, error) {
	n, e := strconv.ParseUint(id, 10, 64)
	if e != nil || strconv.FormatUint(n, 10) != id || (side != "0" && side != "1") {
		return 0, elysium.ErrMalformed
	}
	return h.EncodeOutcome(h.OutcomeID(n), h.SideIndex(side[0]-'0'))
}

// Commit one complete provider envelope only after validation. Any failure
// leaves the response untouched for the existing direct read path.
func (a api) servePreview(ctx context.Context, w http.ResponseWriter, p []string, op string) bool {
	var data any
	var snap elysium.Snapshot
	var err error
	source := map[string]any{"provider": "elysium", "kind": "sequencer_attested", "chainId": 99801}
	switch op {
	case "orderBooks":
		if len(p) != 5 {
			return false
		}
		enc, e := parseSide(p[2], p[4])
		if e != nil {
			return false
		}
		var b elysium.Book
		b, snap, err = a.preview.L2Book(ctx, enc)
		coin, _ := enc.Coin()
		if err != nil || b.Data.Network != h.Testnet || b.Data.Coin != coin || b.Data.Time != snap.TimeMS {
			return false
		}
		d := bookData(b.Data)
		d["spotPx"] = b.Spot
		data = d
	case "outcomeBalances":
		if len(p) != 5 {
			return false
		}
		addr := h.Address(p[2])
		enc, e := parseSide(p[3], p[4])
		if e != nil || addr.Validate() != nil {
			return false
		}
		var b h.SpotBalance
		b, snap, err = a.preview.SpotBalance(ctx, addr, enc)
		token, _ := enc.Token()
		if err != nil || string(b.Coin) != string(token) {
			return false
		}
		data = []map[string]any{{"coin": b.Coin, "total": b.Total, "hold": b.Hold, "entryNotional": b.EntryNotional, "outcome": p[3], "side": p[4]}}
	case "settlementReporting":
		if len(p) != 4 {
			return false
		}
		id, e := strconv.ParseUint(p[2], 10, 32)
		if e != nil || strconv.FormatUint(id, 10) != p[2] {
			return false
		}
		var status elysium.Status
		status, snap, err = a.preview.OutcomeStatus(ctx, h.OutcomeID(id))
		if err != nil || status.Code == 0 || status.Code > 3 {
			return false
		}
		source["outcomeStatus"] = status.Code
		source["question"] = status.Question
		if status.Code >= 2 {
			report := map[string]any{"id": p[2], "authentication": "Sequencer-attested", "status": status.Code, "details": "Settled · payout unavailable"}
			if status.Code == 2 {
				if status.Payout == nil {
					return false
				}
				low, loErr := status.Payout.Cmp("0")
				high, hiErr := status.Payout.Cmp("1")
				if loErr != nil || hiErr != nil || low < 0 || high > 0 || (status.Question != nil && low != 0 && high != 0) {
					return false
				}
				complement, e := h.Decimal("1").Sub(*status.Payout)
				if e != nil {
					return false
				}
				report["fraction"] = *status.Payout
				report["complement"] = complement
				report["details"] = "EL1Read settlement observation"
			}
			data = report
		}
	default:
		return false
	}
	if !snap.Fresh(time.Now()) || ctx.Err() != nil {
		return false
	}
	source["snapshot"] = snap
	source["sourceTimestamp"] = strconv.FormatUint(snap.TimeMS, 10)
	envelope := map[string]any{"network": h.Testnet, "mode": "upstream", "observedAt": snap.ObservedAt, "data": data, "provenance": source}
	if op == "outcomeBalances" {
		envelope["owner"] = p[2]
	}
	json.NewEncoder(w).Encode(envelope)
	return true
}
