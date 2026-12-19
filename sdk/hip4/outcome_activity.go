package hip4

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/coder/websocket"
)

// OutcomeActivity holds two independent WebSocket observations for one side.
type OutcomeActivity struct {
	// Volume is the reported dayNtlVlm in quote units.
	Volume Decimal
	// VolumeAt is the local receipt time, since the context has no source timestamp.
	VolumeAt time.Time
	// Trades contains a recent batch in descending time order, never a full day count.
	Trades []OutcomeTrade
	// TradesAt is the receipt time of the batch, including an empty batch.
	TradesAt time.Time
}

func (a *OutcomeActivity) accept(coin Coin, msg streamEnvelope, now time.Time) error {
	switch msg.Channel {
	case "activeSpotAssetCtx":
		var outer, inner Coin
		var raw json.RawMessage
		var volume Decimal
		if decodeDomainObject(msg.Data, requiredField("coin", &outer), requiredField("ctx", &raw)) != nil ||
			decodeDomainObject(raw, requiredField("coin", &inner), requiredField("dayNtlVlm", &volume)) != nil || outer != coin || inner != coin {
			return modelError("ctx", "invalid spot context")
		}
		if cmp, e := volume.Cmp("0"); e != nil || cmp < 0 {
			return modelError("dayNtlVlm", "invalid volume")
		}
		a.Volume, a.VolumeAt = volume, now
	case "trades":
		var rows []OutcomeTrade
		if json.Unmarshal(msg.Data, &rows) != nil || rows == nil || len(rows) > 1000 {
			return modelError("trades", "invalid batch")
		}
		seen := map[[2]uint64]bool{}
		for _, r := range rows {
			key := [2]uint64{r.Time, r.ID}
			lo, e := r.Price.Cmp("0")
			hi, _ := r.Price.Cmp("1")
			size, se := r.Quantity.Cmp("0")
			if r.Coin != coin || seen[key] || r.Time == 0 || r.Time > uint64(now.Add(5*time.Second).UnixMilli()) || e != nil || se != nil || lo < 0 || hi > 0 || size <= 0 {
				return modelError("trades", "invalid execution")
			}
			seen[key] = true
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Time > rows[j].Time })
		a.Trades, a.TradesAt = rows, now
	default:
		return modelError("channel", "unexpected activity message")
	}
	return nil
}

// OutcomeActivitySnapshot reads the initial public spot context and trades batch
// through the SDK's shared connection, subscription and message budgets.
func (c *StreamClient) OutcomeActivitySnapshot(ctx context.Context, enc OutcomeEncoding) (OutcomeActivity, error) {
	var a OutcomeActivity
	coin, err := enc.Coin()
	if err != nil {
		return a, err
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	for range 2 {
		release, e := c.admission.acquireSubscription(ctx)
		if e != nil {
			return a, e
		}
		defer release()
	}
	snapshot := *c
	budgets := *c.admission
	budgets.connections, budgets.connectionRate = budgets.activitySlots, budgets.activityRate
	snapshot.admission = &budgets
	session, err := snapshot.connectAdmitted(ctx)
	if err != nil {
		return a, err
	}
	defer session.Close()
	for _, kind := range []string{"activeAssetCtx", "trades"} {
		raw, e := json.Marshal(streamRequest{streamMethodSubscribe, streamSubscription{kind, coin}})
		if e != nil {
			return a, e
		}
		if e = c.writeStreamMessage(ctx, session.conn, raw); e != nil {
			return a, e
		}
	}
	for range 16 {
		kind, b, e := session.conn.Read(ctx)
		if e != nil {
			return a, e
		}
		if kind != websocket.MessageText {
			return a, modelError("activity", "expected text")
		}
		msg, e := decodeStreamEnvelope(b)
		if e != nil {
			return a, e
		}
		if msg.Channel == streamChannelAck {
			continue
		}
		if e = a.accept(coin, msg, time.Now().UTC()); e != nil {
			return a, e
		}
		if !a.TradesAt.IsZero() && !a.VolumeAt.IsZero() {
			return a, nil
		}
	}
	return a, modelError("activity", "incomplete snapshot")
}
