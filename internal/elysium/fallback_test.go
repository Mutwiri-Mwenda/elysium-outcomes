package elysium

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"golang.org/x/time/rate"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const testKey = "dummy_key-123"

func configured(t *testing.T) *Client {
	t.Helper()
	t.Setenv("ELYSIUM_ALCHEMY_API_KEY", testKey)
	c, err := NewFromEnv(hip4.Testnet)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestAlchemyConfig(t *testing.T) {
	t.Setenv("ELYSIUM_ALCHEMY_API_KEY", "")
	if c, e := NewFromEnv(hip4.Testnet); e != nil || c.fallback != nil {
		t.Fatal("unexpected backup")
	}
	t.Setenv("ELYSIUM_ALCHEMY_API_KEY", "invalid/key")
	if _, e := NewFromEnv(hip4.Testnet); e == nil || strings.Contains(e.Error(), "invalid/key") {
		t.Fatal("unsafe configuration")
	}
	t.Setenv("ELYSIUM_ALCHEMY_API_KEY", testKey)
	for _, n := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
		c, e := NewFromEnv(n)
		if e != nil || c.fallback.endpoint() != "https://elysium-"+string(n)+".g.alchemy.com/v2/"+testKey || c.fallback.network.ChainID != c.network.ChainID {
			t.Fatal(n)
		}
	}
}

func TestAlchemyProbeBudgetAndProvenance(t *testing.T) {
	c := configured(t)
	old := limiter
	limiter = rate.NewLimiter(0, 4)
	defer func() { limiter = old }()
	var calls []string
	transport := mockTransport(func(r *http.Request) (*http.Response, error) {
		var req struct {
			ID     uint64
			Method string
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Fatal("request")
		}
		provider := "native"
		number := "0x1"
		if r.URL.Host == "elysium-testnet.g.alchemy.com" {
			provider = "alchemy"
			number = "0x2"
			if r.URL.Path != "/v2/"+testKey {
				t.Fatal("missing key")
			}
		} else if r.URL.String() != c.network.URL {
			t.Fatal("unexpected endpoint")
		}
		calls = append(calls, provider+"/"+req.Method)
		var value any = "0x185d9"
		switch req.Method {
		case "eth_getBlockByNumber":
			if provider == "native" {
				return response(503, ""), nil
			}
			value = map[string]string{"number": number, "hash": "0x" + strings.Repeat("ab", 32), "timestamp": "0x3"}
		case "eth_blockNumber":
			value = number
		}
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": value})
		return response(200, string(body)), nil
	})
	c.http.Transport = transport
	c.fallback.http.Transport = transport
	o, e := c.Probe(context.Background())
	raw, _ := json.Marshal(o)
	if e != nil || o.BlockNumber != "0x2" || o.Provider != "alchemy" || o.Endpoint != "https://elysium-testnet.g.alchemy.com" || strings.Contains(string(raw), testKey) {
		t.Fatal("incorrect fallback observation", e)
	}
	want := "native/eth_chainId native/eth_blockNumber native/eth_chainId native/eth_getBlockByNumber alchemy/eth_chainId alchemy/eth_blockNumber alchemy/eth_chainId alchemy/eth_getBlockByNumber"
	if strings.Join(calls, " ") != want || limiter.Tokens() != 0 {
		t.Fatal(calls, limiter.Tokens())
	}
	if c.Read(context.Background(), "eth_chainId", nil, new(string)) == nil || len(calls) != 8 {
		t.Fatal("budget bypass")
	}
}

func TestAlchemyReadBoundaries(t *testing.T) {
	for _, tc := range []struct {
		method string
		status int
		chain  string
		want   error
		calls  int
	}{
		{"eth_sendRawTransaction", 503, "", ErrUnsupported, 0},
		{"eth_sendTransaction", 503, "", ErrUnsupported, 0},
		{"eth_chainId", 200, "0x185d9", nil, 1},
		{"eth_chainId", 200, "0x1863d", ErrNetwork, 1},
		{"eth_chainId", 200, "bad", ErrMalformed, 1},
		{"eth_blockNumber", 429, "0x1863d", ErrNetwork, 2},
	} {
		c := configured(t)
		calls := 0
		transport := mockTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			status := tc.status
			if calls > 1 {
				status = 200
			}
			return response(status, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"result":%q}`, tc.chain)), nil
		})
		c.http.Transport = transport
		c.fallback.http.Transport = transport
		_, err := c.ReadWithProvider(context.Background(), tc.method, nil, new(string))
		if !errors.Is(err, tc.want) || calls != tc.calls {
			t.Fatal(tc, err, calls)
		}
	}
}

func TestAlchemyErrorsRedacted(t *testing.T) {
	for _, kind := range []string{"transport", "rpc", "http"} {
		c := configured(t)
		c.http.Transport = mockTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })
		c.fallback.http.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
			switch kind {
			case "rpc":
				return response(200, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":%q,"data":%q}}`, testKey, testKey)), nil
			case "http":
				resp := response(401, "")
				resp.Header.Set("Retry-After", testKey)
				return resp, nil
			default:
				return nil, errors.New(r.URL.String())
			}
		})
		p, e := c.ReadWithProvider(context.Background(), "eth_chainId", nil, new(string))
		if p != "alchemy" || e == nil || strings.Contains(fmt.Sprintf("%v %#v %v", e, e, errors.Unwrap(e)), testKey) {
			t.Fatal("unsafe error", kind)
		}
	}
}
