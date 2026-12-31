// Package elysium provides bounded, read-only Elysium RPC access. Connectivity
// never establishes EL1Read, EL1Write, HIP-4 or settlement compatibility.
package elysium

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"golang.org/x/time/rate"
)

var (
	ErrNetwork     = errors.New("Elysium network identity mismatch")
	ErrMalformed   = errors.New("malformed RPC response")
	ErrUnsupported = errors.New("unverified or unsupported Elysium operation")
	ErrAdmission   = errors.New("RPC concurrency limit reached")
)

type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("RPC error %d: %s", e.Code, e.Message) }

type HTTPError struct {
	Status     int
	RetryAfter string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("RPC HTTP status %d", e.Status) }

type TransportError struct{ Err error }

func (e *TransportError) Error() string { return "Elysium RPC transport: " + e.Err.Error() }
func (e *TransportError) Unwrap() error { return e.Err }

type Network struct {
	Name    hip4.Network
	URL     string
	ChainID uint64
}

func ForNetwork(n hip4.Network) (Network, error) {
	switch n {
	case hip4.Mainnet:
		return Network{n, "https://rpc.elysium.kinetiq.xyz", 99901}, nil
	case hip4.Testnet:
		return Network{n, "https://testnet-rpc.elysium.kinetiq.xyz", 99801}, nil
	default:
		return Network{}, ErrNetwork
	}
}

// Shared admission applies across clients and networks. There is no unbounded queue.
var admission = make(chan struct{}, 8)
var limiter = rate.NewLimiter(10, 8)

type Client struct {
	provider string
	fallback *Client
	endpoint func() string
	network  Network
	http     *http.Client
	id       atomic.Uint64
}

func New(n hip4.Network) (*Client, error) {
	network, err := ForNetwork(n)
	if err != nil {
		return nil, err
	}
	return &Client{provider: "elysium", network: network, http: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func Quantity(s string) (uint64, error) {
	if !strings.HasPrefix(s, "0x") || len(s) < 3 || (len(s) > 3 && s[2] == '0') {
		return 0, ErrMalformed
	}
	for _, c := range s[2:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return 0, ErrMalformed
		}
	}
	n, e := strconv.ParseUint(s[2:], 16, 64)
	if e != nil {
		return 0, ErrMalformed
	}
	return n, nil
}
func Data(s string) ([]byte, error) {
	if !strings.HasPrefix(s, "0x") {
		return nil, ErrMalformed
	}
	b, e := hex.DecodeString(s[2:])
	if e != nil {
		return nil, ErrMalformed
	}
	return b, nil
}
func (c *Client) rpc(ctx context.Context, method string, params any, out any) error {
	id := c.id.Add(1)
	body, err := json.Marshal(struct {
		Version string `json:"jsonrpc"`
		ID      uint64 `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params"`
	}{"2.0", id, method, params})
	if err != nil {
		return err
	}
	b, err := c.post(ctx, body)
	if err != nil {
		return err
	}
	var wire struct {
		Version string          `json:"jsonrpc"`
		ID      uint64          `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *RPCError       `json:"error"`
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&wire) != nil || decoder.Decode(new(any)) != io.EOF || wire.Version != "2.0" || wire.ID != id {
		return ErrMalformed
	}
	if wire.Error != nil {
		if len(wire.Result) != 0 {
			return ErrMalformed
		}
		return wire.Error
	}
	if len(wire.Result) == 0 || string(wire.Result) == "null" || json.Unmarshal(wire.Result, out) != nil {
		return ErrMalformed
	}
	return nil
}

// Read permits only an explicit read-only allowlist. Every operation rechecks
// chain identity; no successful validation leaks across networks or requests.
func (c *Client) Read(ctx context.Context, method string, params any, out any) error {
	_, err := c.ReadWithProvider(ctx, method, params, out)
	return err
}

// ReadWithProvider reports the selected provider without exposing its credentials.
func (c *Client) ReadWithProvider(ctx context.Context, method string, params any, out any) (string, error) {
	return c.withProvider(ctx, func(ctx context.Context, client *Client) error {
		return client.read(ctx, method, params, out)
	})
}

func (c *Client) read(ctx context.Context, method string, params any, out any) error {
	switch method {
	case "eth_chainId", "eth_blockNumber", "eth_getBlockByNumber", "eth_getCode", "eth_call":
	default:
		return ErrUnsupported
	}
	safe, err := readParams(method, params)
	if err != nil {
		return err
	}
	params = safe
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	select {
	case admission <- struct{}{}:
		defer func() { <-admission }()
	default:
		return ErrAdmission
	}
	if err := limiter.Wait(ctx); err != nil {
		return err
	}
	var chain string
	if err := c.rpc(ctx, "eth_chainId", []any{}, &chain); err != nil {
		return err
	}
	id, err := Quantity(chain)
	if err != nil {
		return err
	}
	if id != c.network.ChainID {
		return ErrNetwork
	}
	if method == "eth_chainId" {
		b, _ := json.Marshal(chain)
		return json.Unmarshal(b, out)
	}
	if method == "eth_call" || method == "eth_getCode" || method == "eth_blockNumber" {
		var value string
		if err := c.rpc(ctx, method, params, &value); err != nil {
			return err
		}
		if method == "eth_blockNumber" {
			if _, err := Quantity(value); err != nil {
				return err
			}
		} else {
			data, err := Data(value)
			if err != nil {
				return err
			}
			if method == "eth_call" && len(data) == 0 {
				return ErrMalformed
			}
		}
		encoded, _ := json.Marshal(value)
		return json.Unmarshal(encoded, out)
	}
	var raw json.RawMessage
	if err := c.rpc(ctx, method, params, &raw); err != nil {
		return err
	}
	var header struct{ Number, Hash, Timestamp string }
	if json.Unmarshal(raw, &header) != nil || header.Number != safe[0] {
		return ErrMalformed
	}
	if h, err := Data(header.Hash); err != nil || len(h) != 32 {
		return ErrMalformed
	}
	if _, err := Quantity(header.Timestamp); err != nil {
		return ErrMalformed
	}
	return json.Unmarshal(raw, out)
}

type Observation struct {
	Network        hip4.Network `json:"network"`
	Provider       string       `json:"provider"`
	Endpoint       string       `json:"endpoint"`
	ObservedAt     time.Time    `json:"observedAt"`
	ChainID        uint64       `json:"chainId"`
	BlockNumber    string       `json:"blockNumber"`
	BlockHash      string       `json:"blockHash"`
	BlockTimestamp string       `json:"blockTimestamp"`
}

// Probe pins the block lookup to a number, rather than combining two latest reads.
func (c *Client) Probe(ctx context.Context) (Observation, error) {
	var result Observation
	_, err := c.withProvider(ctx, func(ctx context.Context, client *Client) error {
		var e error
		result, e = client.probe(ctx)
		return e
	})
	return result, err
}
func (c *Client) probe(ctx context.Context) (Observation, error) {
	var number string
	if err := c.read(ctx, "eth_blockNumber", []any{}, &number); err != nil {
		return Observation{}, err
	}
	if _, err := Quantity(number); err != nil {
		return Observation{}, err
	}
	var block struct {
		Number    string `json:"number"`
		Hash      string `json:"hash"`
		Timestamp string `json:"timestamp"`
	}
	if err := c.read(ctx, "eth_getBlockByNumber", []any{number, false}, &block); err != nil {
		return Observation{}, err
	}
	hash, err := Data(block.Hash)
	if err != nil || len(hash) != 32 || block.Number != number {
		return Observation{}, ErrMalformed
	}
	if _, err := Quantity(block.Timestamp); err != nil {
		return Observation{}, err
	}
	return Observation{c.network.Name, c.provider, c.network.URL, time.Now().UTC(), c.network.ChainID, number, block.Hash, block.Timestamp}, nil
}

// HIP4 remains closed until an official interface and corresponding live evidence exist.
func (c *Client) HIP4(context.Context, string) error { return ErrUnsupported }

// ValidJSON limits aggregate array entries before allocating typed slices.
func ValidJSON(b []byte, maxItems int) bool {
	d := json.NewDecoder(bytes.NewReader(b))
	return validateJSON(d, 0, &maxItems) == nil && d.Decode(new(any)) == io.EOF
}

// validateJSON rejects duplicate member names and excessive nesting before
// decoding the RPC envelope. encoding/json otherwise accepts the last duplicate.
func validateJSON(d *json.Decoder, depth int, remaining *int) error {
	if depth > 64 {
		return ErrMalformed
	}
	token, err := d.Token()
	if err != nil {
		return ErrMalformed
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return ErrMalformed
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return ErrMalformed
			}
			seen[name] = true
			if err := validateJSON(d, depth+1, remaining); err != nil {
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim('}') {
			return ErrMalformed
		}
	case '[':
		for d.More() {
			if *remaining <= 0 {
				return ErrMalformed
			}
			*remaining--
			if err := validateJSON(d, depth+1, remaining); err != nil {
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim(']') {
			return ErrMalformed
		}
	default:
		return ErrMalformed
	}
	return nil
}

func (c *Client) post(ctx context.Context, body []byte) ([]byte, error) {
	url := c.network.URL
	if c.endpoint != nil {
		url = c.endpoint()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &TransportError{err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, &HTTPError{resp.StatusCode, resp.Header.Get("Retry-After")}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		return nil, &TransportError{err}
	}
	if len(b) > 1<<20 {
		return nil, ErrMalformed
	}
	if !ValidJSON(b, len(b)) {
		return nil, ErrMalformed
	}
	return b, nil
}
