package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOutcomeCandleAdmissionAndValidation(t *testing.T) {
	var calls atomic.Int64
	stamp := uint64(time.Now().Add(-time.Minute).Truncate(time.Minute).UnixMilli())
	body := fmt.Sprintf(`[{"t":%d,"T":%d,"s":"#10","i":"1m","o":"0.4","c":"0.500000000000000001","h":"0.6","l":"0.2","v":"9007199254740993","n":18446744073709551615}]`, stamp, stamp+59999)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Type string `json:"type"`
			Req  struct {
				Coin string `json:"coin"`
			} `json:"req"`
		}
		json.NewDecoder(r.Body).Decode(&payload)
		if payload.Type != OperationCandleSnapshot || payload.Req.Coin != "#10" {
			t.Error("wrong candle identity")
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte(body))
	}))
	defer server.Close()
	cfg := DefaultRateLimitConfig()
	cfg.WeightPerMinute = 1
	cfg.BurstWeight = 210
	client := newAdmittedTestClient(t, server, cfg, 2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := client.OutcomeCandles(ctx, 10, "1m", stamp, stamp+59999); !errors.Is(e, context.Canceled) || calls.Load() != 0 {
		t.Fatal("canceled read attempted", e)
	}
	rows, e := client.OutcomeCandles(context.Background(), 10, "1m", stamp, stamp+59999)
	if e != nil || len(rows) != 1 || rows[0].Close != "0.500000000000000001" || rows[0].Volume != "9007199254740993" || rows[0].Trades != ^uint64(0) {
		t.Fatal("invalid exact candles", rows, e)
	}
	if calls.Load() != 2 || requireAdmissionSnapshot(t, client.RateLimiter().controller).Tokens > 1 {
		t.Fatal("105 units not debited before every attempt")
	}
	if _, e = FixedEndpointWeight(OperationCandleSnapshot); !errors.Is(e, ErrDynamicEndpointWeight) {
		t.Fatal("generic candle admission enabled", e)
	}
	normal := newAdmittedTestClient(t, server, DefaultRateLimitConfig(), 1)
	before := calls.Load()
	if _, e = normal.OutcomeCandles(context.Background(), 10, "1m", stamp, stamp+59999); e == nil || calls.Load() != before {
		t.Fatal("default burst bypassed")
	}
	requireAdmittedClientClean(t, client)
}
func TestOutcomeCandleStrictDecode(t *testing.T) {
	good := `{"t":1000,"T":59999,"s":"#10","i":"1m","o":"0.4","c":"0.5","h":"0.6","l":"0.2","v":"1.00","n":1}`
	for _, raw := range []string{strings.Replace(good, `"v":"1.00",`, "", 1), strings.Replace(good, `"c":"0.5"`, `"c":0.5`, 1), strings.Replace(good, `"c":"0.5"`, `"c":"0.9"`, 1), strings.Replace(good, `"v":"1.00"`, `"v":"-1"`, 1), strings.Replace(good, `"t":1000`, `"t":1000,"t":1000`, 1)} {
		var row OutcomeCandle
		if json.Unmarshal([]byte(raw), &row) == nil {
			t.Fatal("bad candle accepted", raw)
		}
	}
}
