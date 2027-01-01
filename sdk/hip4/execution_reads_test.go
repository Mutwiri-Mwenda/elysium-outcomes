package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNativeReadAdmissionAndRetry(t *testing.T) {
	owner := Address("0x1111111111111111111111111111111111111111")
	for _, tc := range []struct {
		operation string
		weight    int
		body      string
		read      func(context.Context, *Client) error
	}{
		{OperationOrderStatus, 2, `{"status":"unknownOid"}`, func(ctx context.Context, c *Client) error {
			_, e := c.NativeOrderStatus(ctx, owner, "9007199254740993")
			return e
		}},
		{OperationOpenOrders, 20, `[]`, func(ctx context.Context, c *Client) error { _, e := c.NativeOpenOrders(ctx, owner); return e }},
		{OperationUserRole, 60, `{"role":"user"}`, func(ctx context.Context, c *Client) error { _, e := c.NativeAccountRole(ctx, owner); return e }},
		{OperationUserFillsByTime, 121, `[]`, func(ctx context.Context, c *Client) error {
			_, e := c.NativeUserFillsByTime(ctx, owner, 0, 123)
			return e
		}},
		{OperationUserFees, 20, `{"userSpotAddRate":"-0.00001","userSpotCrossRate":"0.0005","activeReferralDiscount":"0.04"}`, func(ctx context.Context, c *Client) error { _, e := c.NativeFees(ctx, owner); return e }},
		{OperationReferral, 20, `{"referredBy":null,"unclaimedRewards":"0","builderRewards":"0"}`, func(ctx context.Context, c *Client) error { _, e := c.NativeReferral(ctx, owner); return e }},
		{OperationUserFills, 121, `[]`, func(ctx context.Context, c *Client) error { _, e := c.NativeUserFills(ctx, owner); return e }},
	} {
		t.Run(tc.operation, func(t *testing.T) {
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload map[string]json.RawMessage
				if json.NewDecoder(r.Body).Decode(&payload) != nil || string(payload["user"]) != `"`+string(owner)+`"` || string(payload["type"]) != `"`+tc.operation+`"` {
					t.Error("wrong owner/type")
				}
				if tc.operation == OperationUserFillsByTime && (string(payload["startTime"]) != "0" || string(payload["endTime"]) != "123" || string(payload["aggregateByTime"]) != "false") {
					t.Error("history scope")
				}
				if tc.operation == OperationOrderStatus && string(payload["oid"]) != "9007199254740993" {
					t.Error("identifier lost precision")
				}
				if calls.Add(1) == 1 {
					w.WriteHeader(503)
					return
				}
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			config := DefaultRateLimitConfig()
			config.WeightPerMinute = 1
			config.BurstWeight = 2 * tc.weight
			client := newAdmittedTestClient(t, server, config, 2)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if e := tc.read(ctx, client); !errors.Is(e, context.Canceled) || calls.Load() != 0 {
				t.Fatal(e, calls.Load())
			}
			start := time.Now()
			if e := tc.read(context.Background(), client); e != nil {
				t.Fatal(e)
			}
			snap := requireAdmissionSnapshot(t, client.RateLimiter().controller)
			refill := time.Since(start).Seconds() * config.RefillRate()
			if calls.Load() != 2 || snap.Tokens > refill+1e-8 {
				t.Fatal("incorrect reserved weight", calls.Load(), snap)
			}
			requireAdmittedClientClean(t, client)
		})
	}
	if _, e := FixedEndpointWeight(OperationUserFills); !errors.Is(e, ErrDynamicEndpointWeight) {
		t.Fatal("generic dynamic bypass", e)
	}
	if _, e := FixedEndpointWeight(OperationRecentTrades); !errors.Is(e, ErrDynamicEndpointWeight) {
		t.Fatal("recentTrades enabled", e)
	}
}
func TestNativeResponseValidation(t *testing.T) {
	good := `{"coin":"#629580","side":"B","limitPx":"0.1","sz":"20","oid":9007199254740993,"timestamp":1797433200000,"origSz":"20","cloid":"0x1234567890abcdef1234567890abcdef"}`
	for _, body := range []string{`{"status":"unknownOid"}`, `{"status":"order","order":{"order":` + good + `,"status":"open","statusTimestamp":1797433200000}}`} {
		var row NativeOrderStatus
		if e := json.Unmarshal([]byte(body), &row); e != nil {
			t.Fatal(e)
		}
	}
	for _, body := range []string{`null`, `{}`, `{"status":"order"}`, `{"status":"order","status":"unknownOid"}`, `{"status":"unknownOid","order":null}`, `{"status":"future"}`} {
		var row NativeOrderStatus
		if json.Unmarshal([]byte(body), &row) == nil {
			t.Fatal("invalid status admitted", body)
		}
	}
	for _, body := range []string{strings.Replace(good, `"oid":9007199254740993`, `"oid":1.1`, 1), strings.Replace(good, `"side":"B"`, `"side":"C"`, 1), strings.Replace(good, `"sz":"20"`, `"sz":"20","sz":"1"`, 1)} {
		var row NativeOrder
		if json.Unmarshal([]byte(body), &row) == nil {
			t.Fatal("invalid order admitted", body)
		}
	}
}
func TestBoundedFillsAndInvalidRequest(t *testing.T) {
	owner := Address("0x1111111111111111111111111111111111111111")
	fill := `{"coin":"#629580","side":"B","px":"0.1","sz":"1","oid":7,"tid":9007199254740993,"time":1797433200000,"fee":"0.001","feeToken":"USDC"}`
	for _, count := range []int{1, 2001} {
		t.Run(strings.Repeat("x", count%10), func(t *testing.T) {
			body := "[" + strings.TrimSuffix(strings.Repeat(fill+",", count), ",") + "]"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
			defer server.Close()
			config := DefaultRateLimitConfig()
			config.WeightPerMinute = 1
			config.BurstWeight = 242
			client := newAdmittedTestClient(t, server, config, 1)
			rows, e := client.NativeUserFills(context.Background(), owner)
			if count == 1 {
				if e != nil || len(rows) != 1 || rows[0].TradeID != 9007199254740993 {
					t.Fatal(rows, e)
				}
			} else if e == nil {
				t.Fatal("unbounded fills accepted")
			}
		})
	}
	c, e := NewClient(Config{Network: Testnet})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.NativeOrderStatus(context.Background(), owner, "0001"); e == nil {
		t.Fatal("noncanonical identifier")
	}
	if _, e = c.NativeOpenOrders(context.Background(), "invalid"); e == nil {
		t.Fatal("invalid owner")
	}
}

func TestDefaultFillsBudgetFailsBeforeHTTP(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.Write([]byte("[]")) }))
	defer server.Close()
	client, e := NewClient(Config{Network: Testnet, BaseURL: server.URL})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = client.NativeUserFills(context.Background(), "0x1111111111111111111111111111111111111111"); e == nil || calls.Load() != 0 {
		t.Fatal("fills bypassed default budget", e, calls.Load())
	}
}

func TestNativeRoleAndAbstractionReadContracts(t *testing.T) {
	owner := Address("0x1111111111111111111111111111111111111111")
	role := marketReadClient(t, Testnet, OperationUserRole, "user", owner, []byte(`{"role":"user"}`))
	if got, e := role.NativeAccountRole(context.Background(), owner); e != nil || got != "user" {
		t.Fatal(got, e)
	}
	mode := marketReadClient(t, Testnet, OperationUserAbstraction, "user", owner, []byte(`"default"`))
	if got, e := mode.NativeAccountAbstraction(context.Background(), owner); e != nil || got != "default" {
		t.Fatal(got, e)
	}
	malformed := marketReadClient(t, Testnet, OperationUserRole, "user", owner, []byte(`{}`))
	if _, e := malformed.NativeAccountRole(context.Background(), owner); e == nil {
		t.Fatal("missing native role accepted")
	}
	for _, op := range []string{OperationUserRole, OperationUserAbstraction} {
		if weight, e := FixedEndpointWeight(op); e != nil || weight != func() int {
			if op == OperationUserRole {
				return 60
			}
			return 20
		}() {
			t.Fatal(op, weight, e)
		}
	}
}

func TestRejectAmbiguousTerms(t *testing.T) {
	var fees FeeRates
	if json.Unmarshal([]byte(`{"userSpotAddRate":"1","userSpotAddRate":"0","userSpotCrossRate":"0.2","activeReferralDiscount":"0.03"}`), &fees) == nil {
		t.Fatal("duplicate rate")
	}
	var ref Referral
	if json.Unmarshal([]byte(`{"referredBy":{},"builderRewards":"1","unclaimedRewards":"0"}`), &ref) == nil {
		t.Fatal("incomplete referral")
	}
}
