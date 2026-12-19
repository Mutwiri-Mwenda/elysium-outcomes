package main

import (
	"context"
	"errors"
	"strconv"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

// Reserve headroom for long-lived book workers even on cache misses.
var hip4ActivityBusy = errors.New("activity capacity reached")

func activityData(ctx context.Context, n hip4.Network, enc hip4.OutcomeEncoding) (map[string]any, error) {
	c, e := hip4.NewStreamClient(hip4.StreamConfig{Network: n})
	if e != nil {
		return nil, e
	}
	a, e := c.OutcomeActivitySnapshot(ctx, enc)
	if errors.Is(e, hip4.ErrStreamConnectionCapacity) || errors.Is(e, hip4.ErrStreamConnectionRate) {
		return nil, hip4ActivityBusy
	}
	if e != nil && a.VolumeAt.IsZero() && a.TradesAt.IsZero() {
		return nil, e
	}
	return activityView(enc, a), nil
}
func activityView(enc hip4.OutcomeEncoding, a hip4.OutcomeActivity) map[string]any {
	coin, _ := enc.Coin()
	data := map[string]any{"coin": coin}
	if !a.VolumeAt.IsZero() {
		data["dayNotional"] = a.Volume
		data["volumeAt"] = a.VolumeAt
	}
	if !a.TradesAt.IsZero() {
		// Check ties before truncating the display batch.
		for _, trade := range a.Trades {
			if trade.Time != a.Trades[0].Time {
				break
			}
			if cmp, err := trade.Price.Cmp(a.Trades[0].Price); err != nil || cmp != 0 {
				data["multipleLatestPrices"] = true
				break
			}
		}
		rows := []map[string]string{}
		for _, r := range a.Trades[:min(12, len(a.Trades))] {
			rows = append(rows, map[string]string{"id": strconv.FormatUint(r.ID, 10), "time": strconv.FormatUint(r.Time, 10), "price": r.Price.String(), "quantity": r.Quantity.String(), "side": r.Side})
		}
		data["trades"] = rows
		data["tradesAt"] = a.TradesAt
	}
	return data
}
