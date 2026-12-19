package elysium

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func fixture(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	c, _ := New(hip4.Testnet)
	c.network.URL = s.URL
	c.http = s.Client()
	return c
}
func TestRPCRejectsUntrustedResponses(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       error
	}{
		{"duplicate id", `{"jsonrpc":"2.0","id":99,"id":1,"result":"0x185d9"}`, 200, ErrMalformed},
		{"unknown member", `{"jsonrpc":"2.0","id":1,"result":"0x185d9","extra":1}`, 200, ErrMalformed},
		{"wrong chain", `{"jsonrpc":"2.0","id":1,"result":"0x1863d"}`, 200, ErrNetwork},
		{"wrong id", `{"jsonrpc":"2.0","id":99,"result":"0x185d9"}`, 200, ErrMalformed},
		{"missing version", `{"id":1,"result":"0x185d9"}`, 200, ErrMalformed},
		{"null", `{"jsonrpc":"2.0","id":1,"result":null}`, 200, ErrMalformed},
		{"trailing", `{"jsonrpc":"2.0","id":1,"result":"0x185d9"} {}`, 200, ErrMalformed},
		{"bad JSON", `<html>`, 200, ErrMalformed},
		{"invalid hex", `{"jsonrpc":"2.0","id":1,"result":"0x0185d9"}`, 200, ErrMalformed},
		{"ambiguous", `{"jsonrpc":"2.0","id":1,"result":"0x185d9","error":{"code":-1,"message":"bad"}}`, 200, ErrMalformed},
		{"oversized", strings.Repeat("x", (1<<20)+1), 200, ErrMalformed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) })
			var out string
			if err := c.Read(context.Background(), "eth_blockNumber", []any{}, &out); !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}
}
func TestReadOnlyAndRateLimit(t *testing.T) {
	calls := 0
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(429)
	})
	var out string
	if !errors.Is(c.Read(context.Background(), "eth_sendRawTransaction", nil, &out), ErrUnsupported) || calls != 0 {
		t.Fatal("write reached transport")
	}
	err := c.Read(context.Background(), "eth_blockNumber", nil, &out)
	var status *HTTPError
	if !errors.As(err, &status) || status.Status != 429 || status.RetryAfter != "3" || calls != 1 {
		t.Fatal(err, calls)
	}
	if !errors.Is(c.HIP4(context.Background(), "prices"), ErrUnsupported) {
		t.Fatal("HIP4 enabled")
	}
}
func TestCancellationAndDeadline(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			t.Error("request did not cancel")
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out string
	if err := c.Read(ctx, "eth_blockNumber", nil, &out); err == nil {
		t.Fatal("cancelled request succeeded")
	}
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.Read(ctx, "eth_blockNumber", nil, &out); err == nil {
		t.Fatal("deadline request succeeded")
	}
}
func TestProbeAndIsolation(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     uint64
			Method string
		}
		json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "eth_chainId":
			result = "0x185d9"
		case "eth_blockNumber":
			result = "0x1"
		case "eth_getBlockByNumber":
			result = map[string]string{"number": "0x1", "hash": "0x" + strings.Repeat("ab", 32), "timestamp": "0x2"}
		}
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	})
	observation, err := c.Probe(context.Background())
	if err != nil || observation.Network != hip4.Testnet || observation.Provider != "elysium" || observation.ObservedAt.IsZero() {
		t.Fatal(observation, err)
	}
	c.network.ChainID = 99901
	if _, err = c.Probe(context.Background()); !errors.Is(err, ErrNetwork) {
		t.Fatal("identity cached across network", err)
	}
	if _, err = New("unknown"); !errors.Is(err, ErrNetwork) {
		t.Fatal(err)
	}
}
func TestHex(t *testing.T) {
	for _, s := range []string{"", "0x", "0X1", "0x01", "0xg", "0x10000000000000000"} {
		if _, err := Quantity(s); err == nil {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"0x0", "0x1", "0xffff"} {
		if _, err := Quantity(s); err != nil {
			t.Fatal(s, err)
		}
	}
	for _, s := range []string{"0x0", "g", "0xgg"} {
		if _, err := Data(s); err == nil {
			t.Fatal(s)
		}
	}
}

func TestCallEmptyAndMalformedData(t *testing.T) {
	for _, value := range []string{"0x", "0x1", "0xzz"} {
		t.Run(value, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					ID     uint64
					Method string
				}
				json.NewDecoder(r.Body).Decode(&req)
				result := value
				if req.Method == "eth_chainId" {
					result = "0x185d9"
				}
				json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
			})
			var out string
			if err := c.Read(context.Background(), "eth_call", []any{map[string]string{"to": arbSys, "data": "0x051038f2"}, "0x1"}, &out); !errors.Is(err, ErrMalformed) {
				t.Fatal(err)
			}
		})
	}
}
func TestBoundedAdmission(t *testing.T) {
	for range cap(admission) {
		admission <- struct{}{}
	}
	defer func() {
		for range cap(admission) {
			<-admission
		}
	}()
	c, _ := New(hip4.Testnet)
	var out string
	if err := c.Read(context.Background(), "eth_chainId", nil, &out); !errors.Is(err, ErrAdmission) {
		t.Fatal(err)
	}
}

func TestSystemVersionStrictABI(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		valid       bool
	}{
		{"valid", "0x" + strings.Repeat("00", 31) + "74", true},
		{"empty", "0x", false}, {"short", "0x74", false},
		{"overflow", "0x01" + strings.Repeat("00", 31), false},
		{"invalid offset", "0x" + strings.Repeat("00", 32), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					ID     uint64
					Method string
				}
				json.NewDecoder(r.Body).Decode(&req)
				value := tc.value
				if req.Method == "eth_chainId" {
					value = "0x185d9"
				}
				if req.Method == "eth_getCode" {
					value = "0x"
				}
				json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": value})
			})
			s, err := c.InspectSystem(context.Background(), "0x1")
			if tc.valid {
				if err != nil || s.NitroArbOSVersion != 61 || s.Code != "0x" {
					t.Fatal(s, err)
				}
			} else if !errors.Is(err, ErrMalformed) {
				t.Fatal(s, err)
			}
		})
	}
}
func TestReadParameters(t *testing.T) {
	for _, v := range []struct {
		method string
		p      []any
	}{
		{"eth_call", []any{map[string]string{"to": arbSys, "data": "0x00000000", "value": "0x1"}, "0x1"}},
		{"eth_call", []any{map[string]string{"to": arbSys, "data": "0x" + strings.Repeat("aa", 4097)}, "0x1"}},
		{"eth_call", []any{map[string]string{"to": arbSys, "data": "0xabc"}, "0x1"}},
		{"eth_getCode", []any{"0x12", "0x1"}}, {"eth_getCode", []any{arbSys, "latest"}}, {"eth_getBlockByNumber", []any{"0x1", true}}, {"eth_chainId", []any{1}},
	} {
		if _, err := readParams(v.method, v.p); err == nil {
			t.Fatal(v.method)
		}
	}
}
