package hip4

import (
	"context"
	"fmt"
	"time"
)

// OperationCandleSnapshot names the response-dependent native candle read.
const OperationCandleSnapshot = "candleSnapshot"

// OutcomeCandle is a native executed-trade OHLC bucket, never a quote midpoint.
type OutcomeCandle struct {
	// Start is the bucket opening timestamp in milliseconds, not an individual execution time.
	Start uint64 `json:"t"`
	// End is the bucket closing timestamp in milliseconds; an open bucket may end in the future.
	End uint64 `json:"T"`
	// Coin binds the candle to the requested outcome side.
	Coin Coin `json:"s"`
	// Interval is the native aggregation interval.
	Interval string `json:"i"`
	// Open is the first reported trade price in the bucket.
	Open Decimal `json:"o"`
	// Close is the latest reported trade price in the bucket.
	Close Decimal `json:"c"`
	// High is the highest reported trade price in the bucket.
	High Decimal `json:"h"`
	// Low is the lowest reported trade price in the bucket.
	Low Decimal `json:"l"`
	// Volume is the native reported executed base quantity, not quote notional.
	Volume Decimal `json:"v"`
	// Trades is the native reported trade count.
	Trades uint64 `json:"n"`
}

// UnmarshalJSON rejects missing, duplicate, null and invalid candle fields.
func (c *OutcomeCandle) UnmarshalJSON(raw []byte) error {
	var next OutcomeCandle
	if err := decodeDomainObject(raw, requiredField("t", &next.Start), requiredField("T", &next.End), requiredField("s", &next.Coin), requiredField("i", &next.Interval), requiredField("o", &next.Open), requiredField("c", &next.Close), requiredField("h", &next.High), requiredField("l", &next.Low), requiredField("v", &next.Volume), requiredField("n", &next.Trades)); err != nil {
		return err
	}
	if next.Start == 0 || next.End < next.Start {
		return modelError("candle", "invalid timestamps")
	}
	for _, price := range []Decimal{next.Open, next.Close, next.High, next.Low} {
		low, e := price.Cmp("0")
		if e != nil {
			return e
		}
		high, e := price.Cmp("1")
		if e != nil {
			return e
		}
		if low < 0 || high > 0 {
			return modelError("candle", "invalid outcome price")
		}
	}
	for _, price := range []Decimal{next.Open, next.Close} {
		lo, _ := price.Cmp(next.Low)
		hi, _ := price.Cmp(next.High)
		if lo < 0 || hi > 0 {
			return modelError("candle", "OHLC envelope mismatch")
		}
	}
	if cmp, _ := next.Volume.Cmp("0"); cmp < 0 {
		return modelError("candle", "negative volume")
	}
	*c = next
	return nil
}

// OutcomeCandles reads at most the documented latest 5000 native buckets.
// HIP-4 compatibility and completeness are market/network dependent; an empty
// result establishes no trading history. Every attempt reserves 105 units:
// base 20 + ceil(5000/60) + one boundary unit. The default 40-unit burst rejects
// this method. Applications must rebalance ONE existing shared egress limiter,
// never create a separate candle budget. recentTrades remains disabled.
func (c *Client) OutcomeCandles(ctx context.Context, encoding OutcomeEncoding, interval string, start, end uint64) ([]OutcomeCandle, error) {
	if c == nil || c.transport == nil || ctx == nil {
		return nil, fmt.Errorf("uninitialized candle reader")
	}
	coin, err := encoding.Coin()
	if err != nil {
		return nil, err
	}
	durations := map[string]uint64{"1m": 60000, "5m": 300000, "15m": 900000, "1h": 3600000, "4h": 14400000, "1d": 86400000}
	duration, ok := durations[interval]
	if !ok || start == 0 || end < start || end-start > uint64((30*24*time.Hour).Milliseconds()) || end > uint64(time.Now().Add(2*time.Second).UnixMilli()) {
		return nil, fmt.Errorf("invalid bounded candle request")
	}
	if err = c.rateLimiter.validate(); err != nil {
		return nil, err
	}
	if err = c.rateLimiter.Config().ValidateWeight(105); err != nil {
		return nil, err
	}
	payload, err := prepareReadPayload(struct {
		Type string `json:"type"`
		Req  struct {
			Coin     Coin   `json:"coin"`
			Interval string `json:"interval"`
			Start    uint64 `json:"startTime"`
			End      uint64 `json:"endTime"`
		} `json:"req"`
	}{Type: OperationCandleSnapshot, Req: struct {
		Coin     Coin   `json:"coin"`
		Interval string `json:"interval"`
		Start    uint64 `json:"startTime"`
		End      uint64 `json:"endTime"`
	}{coin, interval, start, end}})
	if err != nil {
		return nil, err
	}
	request := &preparedReadRequest{operation: OperationCandleSnapshot, payload: payload, weight: 105}
	first := true
	rows, err := executeWithRetry(ctx, c.retryPolicy, c.retryBudget, func(attempt context.Context) (*[]OutcomeCandle, error) {
		reserve := time.Duration(0)
		if !first {
			reserve = c.retryBudget.MinAttemptBudget
		}
		first = false
		return executeAdmittedAttempt[[]OutcomeCandle](attempt, c, request, false, reserve)
	})
	if err != nil {
		return nil, err
	}
	if len(*rows) > 5000 {
		return nil, &DecodeError{Operation: OperationCandleSnapshot, Cause: modelError("candles", "documented cap exceeded")}
	}
	var previous uint64
	for i, row := range *rows {
		if row.Coin != coin || row.Interval != interval || row.Start < start-start%duration || row.Start > end || row.End-row.Start >= duration || (i > 0 && row.Start <= previous) {
			return nil, &DecodeError{Operation: OperationCandleSnapshot, Cause: modelError("candles", "identity, interval or chronology mismatch")}
		}
		previous = row.Start
	}
	return *rows, nil
}
