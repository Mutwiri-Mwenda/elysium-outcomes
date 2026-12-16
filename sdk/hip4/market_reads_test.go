package hip4

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestMarketReadsChargeRetries(t *testing.T) {
	address := Address("0x0334d8effe13d4a3e3b2e0b15b0c458fa69e428a")
	for _, tc := range []struct {
		name  string
		burst int
		body  []byte
		read  func(context.Context, *Client) error
	}{
		{OperationL2Book, 4, []byte(`{"coin":"#10","time":0,"levels":[[],[]]}`), func(ctx context.Context, c *Client) error {
			_, err := c.OutcomeOrderBook(ctx, 10)
			return err
		}},
		{OperationSpotClearinghouseState, 4, []byte(`{"balances":[]}`), func(ctx context.Context, c *Client) error {
			_, err := c.SpotBalances(ctx, address)
			return err
		}},
		{OperationSettledOutcome, 40, marketFixture(t, "settlements/mainnet-29900.json"), func(ctx context.Context, c *Client) error {
			_, err := c.OutcomeSettlement(ctx, 29900)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				_, _ = w.Write(tc.body)
			}))
			defer server.Close()
			config := DefaultRateLimitConfig()
			config.WeightPerMinute = 1
			config.BurstWeight = tc.burst
			client := newAdmittedTestClient(t, server, config, 2)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := tc.read(ctx, client); !errors.Is(err, context.Canceled) || calls.Load() != 0 {
				t.Fatalf("canceled read error = %v, HTTP calls = %d", err, calls.Load())
			}
			begin := time.Now()
			if err := tc.read(context.Background(), client); err != nil {
				t.Fatal(err)
			}
			snapshot := requireAdmissionSnapshot(t, client.RateLimiter().controller)
			refill := time.Since(begin).Seconds() * config.RefillRate()
			if calls.Load() != 2 || snapshot.Tokens < 0 || snapshot.Tokens > refill+1e-9 || refill >= 1 {
				t.Fatalf("expected two debits totaling %d, calls = %d, tokens = %v", tc.burst, calls.Load(), snapshot.Tokens)
			}
			requireAdmittedClientClean(t, client)
		})
	}
}

func TestOutcomeOrderBookOversized(t *testing.T) {
	body := marketFixture(t, "orderbook-629580.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()
	client, err := NewClient(Config{Network: Mainnet, BaseURL: server.URL, MaxResponseSize: 128})
	if err != nil {
		t.Fatal(err)
	}
	if book, err := client.OutcomeOrderBook(context.Background(), 629580); book != nil || !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("oversized book = %+v, err = %v", book, err)
	}
}
