package hyperliquid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type Response struct {
	StatusCode int
	Body       []byte
}

// Failure exposes a sanitized category, never provider response bodies or
// signatures. Ambiguous failures are reconciliation signals, never retry advice.
type Failure struct {
	Class      string
	HTTPStatus int
	Ambiguous  bool
}

func (f *Failure) Error() string { return "native execution: " + f.Class }
func (f *Failure) Unwrap() error {
	if f.Ambiguous {
		return ErrUnknown
	}
	return ErrNativeRejection
}

var ErrNativeRejection = errors.New("definitive native rejection")

type Transport interface {
	Post(context.Context, hip4.Network, []byte) (Response, error)
}
type TransportFunc func(context.Context, hip4.Network, []byte) (Response, error)

func (f TransportFunc) Post(c context.Context, n hip4.Network, b []byte) (Response, error) {
	return f(c, n, b)
}

type disabledTransport struct{}

func (disabledTransport) Post(context.Context, hip4.Network, []byte) (Response, error) {
	return Response{}, ErrDisabled
}

// Adapter is a one-shot native wire adapter. The default remains disabled;
// injected transports are fixture-only. Only TestnetSession constructs a live
// adapter, behind bounded operator approval and a distinct durable journal.
type Adapter struct {
	mu          sync.Mutex
	journal     *execution.Journal
	transport   Transport
	fixture     bool
	liveTestnet bool
}

func NewAdapter(j *execution.Journal) *Adapter {
	return &Adapter{journal: j, transport: disabledTransport{}}
}
func NewFixtureAdapter(j *execution.Journal, t Transport) *Adapter {
	return &Adapter{journal: j, transport: t, fixture: t != nil}
}

// FixtureHTTPTransport exercises actual HTTP framing only against IPv4 loopback.
// It refuses public hosts, userinfo, alternate paths and redirects. No live
// exchange URL is constructible through this checkpoint's HTTP implementation.
type fixtureHTTP struct {
	endpoint string
	client   *http.Client
}

func FixtureHTTPTransport(base string) (Transport, error) {
	u, e := url.Parse(base)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, ErrDisabled
	}
	return &fixtureHTTP{base[:len(base)-len(u.Path)] + "/exchange", &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true, MaxResponseHeaderBytes: 16 << 10, ResponseHeaderTimeout: 5 * time.Second}, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (t *fixtureHTTP) Post(ctx context.Context, n hip4.Network, b []byte) (Response, error) {
	if n != hip4.Testnet {
		return Response{}, ErrDisabled
	}
	req, e := http.NewRequestWithContext(ctx, "POST", t.endpoint, bytes.NewReader(b))
	if e != nil {
		return Response{}, e
	}
	req.Header.Set("Content-Type", "application/json")
	resp, e := t.client.Do(req)
	if e != nil {
		return Response{}, e
	}
	defer resp.Body.Close()
	body, e := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if e != nil || len(body) > 1<<20 {
		return Response{}, ErrUnknown
	}
	return Response{resp.StatusCode, body}, nil
}
func nativeCommitment(p Prepared) execution.NativeAuthorization {
	return execution.NativeAuthorization{Nonce: p.nonce, ExpiresAfter: p.expires, ActionHash: hexHash(p.hash), Digest: hexHash(p.digest)}
}
func (a *Adapter) Submit(ctx context.Context, p Prepared, s Signature, now time.Time) (execution.Record, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if (!a.fixture && !a.liveTestnet) || a.journal == nil || p.intent.Binding.Network != hip4.Testnet {
		return execution.Record{}, ErrDisabled
	}
	if ctx == nil || ctx.Err() != nil || p.purpose != "order" || p.Verify(s, now) != nil {
		return execution.Record{}, ErrAuthorization
	}
	i := p.intent
	i.Native = nativeCommitment(p)
	r, e := a.journal.Get(i.Binding.ClientOrderID)
	if errors.Is(e, execution.ErrIntentNotFound) {
		r, e = a.journal.Apply(execution.Event{Kind: "create_native", At: now, Intent: &i, Binding: i.Binding})
	}
	if e != nil {
		return execution.Record{}, e
	}
	if !a.acceptsMode(r.Mode) || r.Intent != i {
		return r, ErrAuthorization
	}
	if a.liveTestnet && (r.Intent.Native != nativeCommitment(p)) {
		return r, ErrAuthorization
	}
	if r.State == execution.Draft {
		r, e = a.journal.Apply(execution.Event{Kind: "await_authorization", At: now, Binding: i.Binding})
		if e != nil {
			return r, e
		}
	}
	if r.State == execution.AwaitingAuthorization {
		r, e = a.journal.Apply(execution.Event{Kind: "authorize", At: now, Binding: i.Binding, AuthorizationContext: a.authorizationPrefix() + i.Native.Digest})
		if e != nil {
			return r, e
		}
	}
	if r.State != execution.Authorized {
		return r, execution.ErrDuplicate
	}
	// fsync succeeds BEFORE transport invocation. A crash after this marker is
	// indistinguishable from native acceptance and must recover as Unknown.
	r, e = a.journal.Apply(execution.Event{Kind: "dispatch", At: now, Binding: i.Binding})
	if e != nil {
		return r, e
	}
	return a.send(ctx, p, s, r, now)
}
func (a *Adapter) Cancel(ctx context.Context, p Prepared, s Signature, now time.Time) (execution.Record, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if (!a.fixture && !a.liveTestnet) || a.journal == nil || p.intent.Binding.Network != hip4.Testnet {
		return execution.Record{}, ErrDisabled
	}
	if ctx == nil || ctx.Err() != nil || p.purpose != "cancel" || p.Verify(s, now) != nil {
		return execution.Record{}, ErrAuthorization
	}
	r, e := a.journal.Get(p.intent.Binding.ClientOrderID)
	if e != nil {
		return r, e
	}
	original := r.Intent
	original.Native = execution.NativeAuthorization{}
	original.ExpiresAt = p.intent.ExpiresAt
	if !a.acceptsMode(r.Mode) || original != p.intent || (p.cancelID != "" && p.cancelID != r.OrderID) {
		return r, ErrAuthorization
	}
	auth := nativeCommitment(p)
	r, e = a.journal.Apply(execution.Event{Kind: "cancel", At: now, Binding: r.Intent.Binding, Native: auth, AuthorizationContext: a.authorizationPrefix() + auth.Digest})
	if e != nil {
		return r, e
	}
	return a.send(ctx, p, s, r, now)
}
func (a *Adapter) send(ctx context.Context, p Prepared, s Signature, r execution.Record, now time.Time) (execution.Record, error) {
	body, e := p.envelope(s)
	if e != nil {
		return a.unknown(r, now)
	}
	// No loop, retry middleware, provider switch, or request mutation.
	response, e := a.transport.Post(ctx, p.intent.Binding.Network, body)
	if e != nil {
		class := "transport_failure"
		if errors.Is(e, context.DeadlineExceeded) || errors.Is(e, context.Canceled) {
			class = "timeout_or_cancelled"
		}
		return a.unknownFailure(r, now, class, 0)
	}
	if response.StatusCode != 200 || len(response.Body) > 1<<20 {
		class := "ambiguous_http_response"
		if response.StatusCode == 429 {
			class = "rate_limited"
		} else if response.StatusCode >= 500 {
			class = "provider_outage"
		}
		return a.unknownFailure(r, now, class, response.StatusCode)
	}
	event, e := decodeResult(response.Body, p, r, now)
	if e != nil {
		return a.unknownFailure(r, now, "unrecognized_native_response", response.StatusCode)
	}
	if event.Kind == "" {
		return r, nil
	} // cancellation acknowledgement is not terminal evidence
	next, e := a.journal.Apply(event)
	if e != nil {
		return next, errors.Join(ErrUnknown, e)
	}
	if next.State == execution.Rejected {
		return next, &Failure{Class: "native_rejection", HTTPStatus: 200}
	}
	return next, nil
}
func (a *Adapter) unknown(r execution.Record, now time.Time) (execution.Record, error) {
	return a.unknownFailure(r, now, "unknown_native_status", 0)
}
func (a *Adapter) unknownFailure(r execution.Record, now time.Time, class string, status int) (execution.Record, error) {
	next, e := a.journal.Apply(execution.Event{Kind: "unknown", At: now, Binding: r.Intent.Binding})
	return next, errors.Join(&Failure{Class: class, HTTPStatus: status, Ambiguous: true}, e)
}
func decodeResult(b []byte, p Prepared, r execution.Record, now time.Time) (execution.Event, error) {
	event := execution.Event{Kind: "observe", At: now, Binding: r.Intent.Binding, Filled: r.Filled}
	if uniqueJSON(b) != nil {
		return event, ErrResponse
	}
	if !requiredObject(b, "status", "response") {
		return event, ErrResponse
	}
	var reply struct {
		Status   string          `json:"status"`
		Response json.RawMessage `json:"response"`
	}
	if json.Unmarshal(b, &reply) != nil {
		return event, ErrResponse
	}
	if reply.Status == "err" {
		var reason string
		if json.Unmarshal(reply.Response, &reason) != nil || reason == "" {
			return event, ErrResponse
		}
		if p.purpose == "cancel" {
			return event, ErrUnknown
		}
		event.State = execution.Rejected
		return event, nil
	}
	if reply.Status != "ok" {
		return event, ErrResponse
	}
	if !requiredObject(reply.Response, "type", "data") {
		return event, ErrResponse
	}
	var fields map[string]json.RawMessage
	json.Unmarshal(reply.Response, &fields)
	if !requiredObject(fields["data"], "statuses") {
		return event, ErrResponse
	}
	var response struct {
		Type string `json:"type"`
		Data struct {
			Statuses []json.RawMessage `json:"statuses"`
		} `json:"data"`
	}
	if json.Unmarshal(reply.Response, &response) != nil || len(response.Data.Statuses) != 1 {
		return event, ErrResponse
	}
	if p.purpose == "cancel" {
		if response.Type != "cancel" {
			return event, ErrResponse
		}
		var status string
		if json.Unmarshal(response.Data.Statuses[0], &status) == nil && status == "success" {
			return execution.Event{}, nil
		}
		// "already canceled or filled" never erases an earlier fill.
		return event, ErrUnknown
	}
	if response.Type != "order" {
		return event, ErrResponse
	}
	var status map[string]json.RawMessage
	if json.Unmarshal(response.Data.Statuses[0], &status) != nil || len(status) != 1 {
		return event, ErrResponse
	}
	if raw, ok := status["error"]; ok {
		var reason string
		if json.Unmarshal(raw, &reason) != nil || reason == "" {
			return event, ErrResponse
		}
		event.State = execution.Rejected
		return event, nil
	}
	if raw, ok := status["resting"]; ok {
		if !requiredObject(raw, "oid") {
			return event, ErrResponse
		}
		var row struct {
			ID uint64 `json:"oid"`
		}
		if json.Unmarshal(raw, &row) != nil || row.ID == 0 {
			return event, ErrResponse
		}
		event.State = execution.Open
		event.Filled = "0"
		event.OrderID = strconv.FormatUint(row.ID, 10)
		return event, nil
	}
	if raw, ok := status["filled"]; ok {
		if !requiredObject(raw, "oid", "totalSz", "avgPx") {
			return event, ErrResponse
		}
		var row struct {
			ID    uint64       `json:"oid"`
			Size  hip4.Decimal `json:"totalSz"`
			Price hip4.Decimal `json:"avgPx"`
		}
		if json.Unmarshal(raw, &row) != nil || row.ID == 0 {
			return event, ErrResponse
		}
		cmp, e := row.Size.Cmp("0")
		if e != nil || cmp <= 0 {
			return event, ErrResponse
		}
		cmp, e = row.Size.Cmp(p.intent.Quantity)
		if e != nil || cmp > 0 {
			return event, ErrResponse
		}
		pricePositive, err := row.Price.Cmp("0")
		if err != nil || pricePositive <= 0 {
			return event, ErrResponse
		}
		priceBound, err := row.Price.Cmp(p.intent.Price)
		if err != nil || (p.intent.Direction == "buy" && priceBound > 0) || (p.intent.Direction == "sell" && priceBound < 0) {
			return event, ErrResponse
		}
		event.State = execution.PartiallyFilled
		if cmp == 0 {
			event.State = execution.Filled
		}
		event.Filled = row.Size
		event.OrderID = strconv.FormatUint(row.ID, 10)
		return event, nil
	}
	return event, ErrUnknown
}

// Reject duplicate object keys before decoding financial responses. Unknown
// fields can remain forward-compatible; duplicate authority cannot override.
func uniqueJSON(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 32 {
			return ErrResponse
		}
		v, e := d.Token()
		if e != nil {
			return ErrResponse
		}
		if delimiter, ok := v.(json.Delim); ok {
			switch delimiter {
			case '{':
				keys := map[string]bool{}
				for d.More() {
					k, e := d.Token()
					s, ok := k.(string)
					folded := strings.ToLower(s)
					if e != nil || !ok || keys[folded] {
						return ErrResponse
					}
					keys[folded] = true
					if e = walk(depth + 1); e != nil {
						return e
					}
				}
				v, e = d.Token()
				if e != nil || v != json.Delim('}') {
					return ErrResponse
				}
			case '[':
				for d.More() {
					if e = walk(depth + 1); e != nil {
						return e
					}
				}
				v, e = d.Token()
				if e != nil || v != json.Delim(']') {
					return ErrResponse
				}
			default:
				return ErrResponse
			}
		}
		return nil
	}
	if walk(0) != nil {
		return ErrResponse
	}
	if _, e := d.Token(); e != io.EOF {
		return ErrResponse
	}
	return nil
}

func requiredObject(b []byte, keys ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil || fields == nil {
		return false
	}
	for _, key := range keys {
		v, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return false
		}
	}
	return true
}

func (a *Adapter) authorizationPrefix() string {
	if a.liveTestnet {
		return "testnet:verified:"
	}
	return "offline:verified:"
}

// Never dispatch or reconcile a journal record through a different transport.
func (a *Adapter) acceptsMode(mode string) bool {
	if a.liveTestnet {
		return !a.fixture && mode == "testnet_native"
	}
	return a.fixture && mode == "offline_native"
}
