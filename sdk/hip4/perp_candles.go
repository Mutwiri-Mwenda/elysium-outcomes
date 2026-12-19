package hip4

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/coder/websocket"
)

// PerpCandle is a Hyperliquid mainnet perpetual trade bucket. It shares the
// wire fields with outcome candles, but has no probability price bound.
type PerpCandle OutcomeCandle

var perpIntervals = map[string]uint64{"1m": 60000, "5m": 300000, "15m": 900000, "30m": 1800000, "1h": 3600000, "4h": 14400000, "12h": 43200000, "1d": 86400000}
var perpSymbols = []Coin{"BTC", "ETH", "HYPE", "SOL"}

// PerpIntervalMillis returns zero for unsupported mainnet asset and interval pairs.
func PerpIntervalMillis(coin Coin, interval string) uint64 {
	for _, s := range perpSymbols {
		if coin == s {
			return perpIntervals[interval]
		}
	}
	return 0
}

// UnmarshalJSON verifies the native interval, timestamps, prices and base volume.
func (c *PerpCandle) UnmarshalJSON(raw []byte) error {
	var v PerpCandle
	if e := decodeDomainObject(raw, requiredField("t", &v.Start), requiredField("T", &v.End), requiredField("s", &v.Coin), requiredField("i", &v.Interval), requiredField("o", &v.Open), requiredField("h", &v.High), requiredField("l", &v.Low), requiredField("c", &v.Close), requiredField("v", &v.Volume), requiredField("n", &v.Trades)); e != nil {
		return e
	}
	d := PerpIntervalMillis(v.Coin, v.Interval)
	if d == 0 || v.Start == 0 || v.Start%d != 0 || v.Start > uint64(time.Now().Add(2*time.Second).UnixMilli()) || v.End != v.Start+d-1 {
		return modelError("candle", "invalid perpetual interval")
	}
	for _, p := range []Decimal{v.Open, v.High, v.Low, v.Close, v.Volume} {
		if len(p) > 80 {
			return modelError("candle", "oversized decimal")
		}
	}
	for _, p := range []Decimal{v.Open, v.Close} {
		lo, e := p.Cmp(v.Low)
		hi, err := p.Cmp(v.High)
		if e != nil || err != nil || lo < 0 || hi > 0 {
			return modelError("candle", "inconsistent perpetual prices")
		}
	}
	if n, e := v.Low.Cmp("0"); e != nil || n <= 0 {
		return modelError("candle", "invalid low")
	}
	if n, e := v.Volume.Cmp("0"); e != nil || n < 0 {
		return modelError("candle", "invalid volume")
	}
	*c = v
	return nil
}

// PerpCandles reserves the same worst-case response weight as OutcomeCandles.
// A page contains at most 1000 aligned buckets within the venue's 5000 bar window.
func (c *Client) PerpCandles(ctx context.Context, coin Coin, interval string, start, end uint64) ([]PerpCandle, error) {
	d := PerpIntervalMillis(coin, interval)
	now := uint64(time.Now().UnixMilli())
	if c == nil || c.Network() != Mainnet || d == 0 || start == 0 || start%d != 0 || end < start || end > now || end-start >= 1000*d || now-start >= 5000*d {
		return nil, fmt.Errorf("invalid perpetual page")
	}
	if err := c.rateLimiter.Config().ValidateWeight(105); err != nil {
		return nil, err
	}
	payload, err := prepareReadPayload(map[string]any{"type": OperationCandleSnapshot, "req": map[string]any{"coin": coin, "interval": interval, "startTime": start, "endTime": end}})
	if err != nil {
		return nil, err
	}
	request := &preparedReadRequest{operation: OperationCandleSnapshot, payload: payload, weight: 105}
	rows, err := executeAdmittedAttempt[[]PerpCandle](ctx, c, request, false, 0)
	if err != nil {
		return nil, err
	}
	if len(*rows) > 1000 {
		return nil, errPerpPage
	}
	for i, v := range *rows {
		if v.Coin != coin || v.Interval != interval || v.Start < start || v.Start > end || i > 0 && v.Start <= (*rows)[i-1].Start {
			return nil, errPerpPage
		}
	}
	return *rows, nil
}

var errPerpPage = modelError("candle", "invalid perpetual page")

// WatchPerpCandles multiplexes the fixed mainnet universe on one admitted
// socket. The caller controls lifetime and reconnect backoff.
func (c *StreamClient) WatchPerpCandles(ctx context.Context, receive func(PerpCandle)) error {
	if c.network != Mainnet || receive == nil {
		return errPerpPage
	}
	for range len(perpIntervals) * len(perpSymbols) {
		release, e := c.admission.acquireSubscription(ctx)
		if e != nil {
			return e
		}
		defer release()
	}
	client := *c
	budget := *c.admission
	budget.connections, budget.connectionRate = budget.activitySlots, budget.activityRate
	client.admission = &budget
	session, e := client.connectAdmitted(ctx)
	if e != nil {
		return e
	}
	defer session.Close()
	// Leave headroom for concurrent order book and activity writes.
	pace := time.NewTicker(100 * time.Millisecond)
	defer pace.Stop()
	for _, symbol := range perpSymbols {
		for interval := range perpIntervals {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-pace.C:
			}
			msg, e := json.Marshal(map[string]any{"method": "subscribe", "subscription": map[string]any{"type": "candle", "coin": symbol, "interval": interval}})
			if e != nil {
				return e
			}
			if e = c.writeStreamMessage(ctx, session.conn, msg); e != nil {
				return e
			}
		}
	}
	for {
		read, cancel := context.WithTimeout(ctx, 30*time.Second)
		kind, b, e := session.conn.Read(read)
		cancel()
		if e != nil {
			return e
		}
		msg, e := decodeStreamEnvelope(b)
		if e != nil || kind != websocket.MessageText {
			return errPerpPage
		}
		if msg.Channel == streamChannelAck {
			continue
		}
		var candle PerpCandle
		if msg.Channel != "candle" || json.Unmarshal(msg.Data, &candle) != nil {
			return errPerpPage
		}
		receive(candle)
	}
}
