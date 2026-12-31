package hyperliquid

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	secp "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

func clock() time.Time { return time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC) }
func intent() execution.Intent {
	return execution.Intent{Binding: execution.Binding{Provider: "hyperliquid", Network: hip4.Testnet, Owner: "0x1a642f0e3c3af545e7acbd38b07251b3990914f1", Signer: "0x1a642f0e3c3af545e7acbd38b07251b3990914f1", OutcomeID: "62958", Side: 0, AssetID: "100629580", ClientOrderID: "0x1234567890abcdef1234567890abcdef"}, Direction: "buy", TimeInForce: "Gtc", Price: "0.1", Quantity: "20", ExpiresAt: clock().Add(2 * time.Minute)}
}

// Deterministic PUBLIC TEST KEY, never funded; signing exists only in tests.
func sign(p Prepared) Signature {
	key := secp.PrivKeyFromBytes(bytes.Repeat([]byte{1}, 32))
	s := ecdsa.SignCompact(key, p.digest[:], false)
	return Signature{"0x" + hex.EncodeToString(s[1:33]), "0x" + hex.EncodeToString(s[33:]), s[0]}
}
func prepared(t *testing.T) Prepared {
	t.Helper()
	p, e := PrepareOrder(intent(), uint64(clock().UnixMilli()), clock())
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func journal(t *testing.T) *execution.Journal {
	t.Helper()
	j, e := execution.OpenSimulationJournal(filepath.Join(t.TempDir(), "journal"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { j.Close() })
	return j
}
func reply(status string) Response {
	return Response{200, []byte(`{"status":"ok","response":{"type":"order","data":{"statuses":[` + status + `]}}}`)}
}
func TestOfficialSigningVectors(t *testing.T) {
	b, e := os.ReadFile("testdata/official-vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var data struct {
		Vectors []struct {
			Network      hip4.Network
			Purpose      string
			Owner        string
			Nonce        string
			ExpiresAfter string
			Action       json.RawMessage
			MessagePack  string
			ActionHash   string
			Digest       string
			Signature    Signature
		}
	}
	if e = json.Unmarshal(b, &data); e != nil {
		t.Fatal(e)
	}
	if len(data.Vectors) != 8 {
		t.Fatal("missing vectors")
	}
	for _, v := range data.Vectors {
		t.Run(string(v.Network)+"/"+v.Purpose, func(t *testing.T) {
			i := intent()
			i.Binding.Network = v.Network
			i.Binding.Owner = v.Owner
			i.Binding.Signer = v.Owner
			n, _ := strconv.ParseUint(v.Nonce, 10, 64)
			var p Prepared
			var err error
			if v.Purpose == "buy" || v.Purpose == "sell" {
				i.Direction = v.Purpose
				if v.Purpose == "sell" {
					i.TimeInForce = "Alo"
				}
				p, err = PrepareOrder(i, n, clock())
			} else {
				i.TimeInForce = "Alo"
				oid := ""
				if v.Purpose == "cancel" {
					oid = "9007199254740993"
				}
				p, err = PrepareCancel(i, oid, n, clock())
			}
			if err != nil {
				t.Fatal(err)
			}
			if hex.EncodeToString(p.packed) != v.MessagePack || hexHash(p.hash) != v.ActionHash || hexHash(p.digest) != v.Digest {
				t.Fatalf("official encoding/hash mismatch: %+v", p.Preview())
			}
			var want, got any
			json.Unmarshal(v.Action, &want)
			json.Unmarshal(p.action, &got)
			if !reflect.DeepEqual(want, got) {
				t.Fatal("payload mismatch")
			}
			if p.Verify(v.Signature, clock()) != nil {
				t.Fatal("official signature failed recovery")
			}
			if !errors.Is(p.ValidateExecutable(), ErrConstraints) {
				t.Fatal("unverified executable constraints enabled")
			}
		})
	}
}
func TestAuthorizationAndImmutablePreview(t *testing.T) {
	p := prepared(t)
	s := sign(p)
	if p.Verify(s, clock()) != nil {
		t.Fatal("signature failed")
	}
	preview := p.Preview()
	preview.Action[0] = 'x'
	preview.TypedData["message"] = nil
	if p.Verify(s, clock()) != nil {
		t.Fatal("preview mutated preparation")
	}
	for _, change := range []func(*execution.Intent){func(i *execution.Intent) { i.Binding.Network = hip4.Mainnet }, func(i *execution.Intent) { i.Binding.Signer = "0x1111111111111111111111111111111111111111" }, func(i *execution.Intent) { i.Binding.AssetID = "100629581" }, func(i *execution.Intent) { i.Binding.Provider = "elysium" }, func(i *execution.Intent) { i.Price = "0" }, func(i *execution.Intent) { i.Price = "1" }, func(i *execution.Intent) { i.Quantity = "-1" }, func(i *execution.Intent) { i.Quantity = "1e2" }, func(i *execution.Intent) { i.TimeInForce = "Market" }, func(i *execution.Intent) { i.ExpiresAt = clock().Add(-time.Second) }} {
		i := intent()
		change(&i)
		next, e := PrepareOrder(i, p.nonce, clock())
		if e == nil && next.Verify(s, clock()) == nil {
			t.Fatal("modified authorization accepted")
		}
	}
	s.V = 29
	if p.Verify(s, clock()) == nil {
		t.Fatal("invalid recovery byte")
	}
	if p.Verify(sign(p), clock().Add(3*time.Minute)) == nil {
		t.Fatal("expired authorization")
	}
	if _, e := PrepareOrder(intent(), uint64(clock().Add(-72*time.Hour).UnixMilli()), clock()); e == nil {
		t.Fatal("stale nonce")
	}
}
func TestTransportFailureMatrixNoRetry(t *testing.T) {
	cases := []struct {
		name     string
		response Response
		err      error
		state    execution.State
	}{
		{"accepted", reply(`{"resting":{"oid":9007199254740993}}`), nil, execution.Open},
		{"native rejection", reply(`{"error":"Invalid order"}`), nil, execution.Rejected},
		{"action rejection", Response{200, []byte(`{"status":"err","response":"Invalid nonce"}`)}, nil, execution.Rejected},
		{"accepted response lost", Response{}, ioLost{}, execution.Unknown},
		{"timeout before acknowledgement", Response{}, context.DeadlineExceeded, execution.Unknown},
		{"rate limited", Response{429, []byte(`rate limit`)}, nil, execution.Unknown},
		{"provider outage", Response{503, []byte(`unavailable`)}, nil, execution.Unknown},
		{"partial fill", reply(`{"filled":{"oid":7,"totalSz":"5","avgPx":"0.1"}}`), nil, execution.PartiallyFilled},
		{"complete fill", reply(`{"filled":{"oid":7,"totalSz":"20","avgPx":"0.1"}}`), nil, execution.Filled},
		{"duplicate authority", Response{200, []byte(`{"status":"ok","status":"err","response":"bad"}`)}, nil, execution.Unknown},
		{"wrong response type", Response{200, []byte(`{"status":"ok","response":{"type":"cancel","data":{"statuses":["success"]}}}`)}, nil, execution.Unknown},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			j := journal(t)
			p := prepared(t)
			a := NewFixtureAdapter(j, TransportFunc(func(_ context.Context, n hip4.Network, b []byte) (Response, error) {
				calls++
				if n != hip4.Testnet || !bytes.Contains(b, []byte(`"expiresAfter"`)) {
					t.Fatal("bad request")
				}
				return tt.response, tt.err
			}))
			r, e := a.Submit(context.Background(), p, sign(p), clock())
			if r.State != tt.state {
				t.Fatalf("got %+v, %v", r, e)
			}
			if tt.state == execution.Unknown && !errors.Is(e, ErrUnknown) {
				t.Fatal(e)
			}
			if _, e = a.Submit(context.Background(), p, sign(p), clock()); e == nil {
				t.Fatal("duplicate allowed")
			}
			if calls != 1 {
				t.Fatal("financial retry", calls)
			}
		})
	}
}

type ioLost struct{}

func (ioLost) Error() string { return "fixture: native accepted, response lost" }

type reader struct {
	network hip4.Network
	result  *hip4.NativeOrderStatus
	err     error
	owner   string
	cloid   string
}

func (r *reader) Network() hip4.Network { return r.network }
func (r *reader) NativeOrderStatus(_ context.Context, o hip4.Address, id string) (*hip4.NativeOrderStatus, error) {
	r.owner = string(o)
	r.cloid = id
	return r.result, r.err
}
func status(t *testing.T, state, remaining string) *hip4.NativeOrderStatus {
	t.Helper()
	b := fmt.Sprintf(`{"status":"order","order":{"order":{"coin":"#629580","side":"B","limitPx":"0.1","sz":"%s","origSz":"20","oid":7,"timestamp":1797433200000,"cloid":"0x1234567890abcdef1234567890abcdef"},"status":"%s","statusTimestamp":1797433200010}}`, remaining, state)
	var s hip4.NativeOrderStatus
	if e := json.Unmarshal([]byte(b), &s); e != nil {
		t.Fatal(e)
	}
	return &s
}
func TestReconciliationCancellationAndFillRace(t *testing.T) {
	j := journal(t)
	calls := 0
	a := NewFixtureAdapter(j, TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) {
		calls++
		if calls == 1 {
			return reply(`{"resting":{"oid":7}}`), nil
		}
		return Response{200, []byte(`{"status":"ok","response":{"type":"cancel","data":{"statuses":["success"]}}}`)}, nil
	}))
	p := prepared(t)
	r, e := a.Submit(context.Background(), p, sign(p), clock())
	if e != nil {
		t.Fatal(e)
	}
	rd := &reader{network: hip4.Testnet, result: status(t, "open", "15")}
	r, e = a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock())
	if e != nil || r.State != execution.PartiallyFilled || r.Filled != "5" {
		t.Fatal(r, e)
	}
	rd.result = status(t, "filled", "0")
	rd.result.Order.Timestamp--
	if prior, err := a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock()); err == nil || prior.Filled != "5" {
		t.Fatal("accepted stale terminal report")
	}
	if rd.owner != intent().Binding.Owner || rd.cloid != intent().Binding.ClientOrderID {
		t.Fatal("wrong native account query")
	}
	i := intent()
	cancel, e := PrepareCancel(i, "7", p.nonce+1, clock())
	if e != nil {
		t.Fatal(e)
	}
	r, e = a.Cancel(context.Background(), cancel, sign(cancel), clock())
	if e != nil || r.State != execution.CancellationPending {
		t.Fatal(r, e)
	}
	rd.result = status(t, "filled", "0")
	r, e = a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock())
	if e != nil || r.State != execution.Filled || r.Filled != "20" {
		t.Fatal("fill race", r, e)
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
func TestCancelledUnknownAndMismatchedReconciliation(t *testing.T) {
	j := journal(t)
	a := NewFixtureAdapter(j, TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) { return Response{}, ioLost{} }))
	p := prepared(t)
	r, _ := a.Submit(context.Background(), p, sign(p), clock())
	rd := &reader{network: hip4.Testnet, result: &hip4.NativeOrderStatus{Status: "unknownOid"}}
	r, e := a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock())
	if !errors.Is(e, ErrUnknown) || r.State != execution.Unknown {
		t.Fatal(r, e)
	}
	rd.network = hip4.Mainnet
	if _, e = a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock()); !errors.Is(e, ErrAuthorization) {
		t.Fatal(e)
	}
	rd.network = hip4.Testnet
	rd.result = status(t, "open", "20")
	rd.result.Order.Order.Coin = "#629581"
	if _, e = a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock()); !errors.Is(e, ErrAuthorization) {
		t.Fatal(e)
	}
	rd.result = status(t, "rejected", "15")
	if prior, err := a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock()); !errors.Is(err, ErrResponse) || prior.State != execution.Unknown {
		t.Fatal("contradictory rejection resolved an unknown order", prior, err)
	}
	rd.result = status(t, "futureCanceled", "15")
	r, e = a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock())
	if !errors.Is(e, ErrUnknown) || r.State != execution.Unknown {
		t.Fatal("unrecognized native status became terminal", r, e)
	}
	rd.result = status(t, "canceled", "15")
	r, e = a.Reconcile(context.Background(), rd, r.Intent.Binding.ClientOrderID, clock())
	if e != nil || r.State != execution.Cancelled || r.Filled != "5" {
		t.Fatal(r, e)
	}
}
func TestRestartAndNonceReservation(t *testing.T) {
	for _, dispatch := range []bool{false, true} {
		t.Run(strconv.FormatBool(dispatch), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "journal")
			j, e := execution.OpenSimulationJournal(dir)
			if e != nil {
				t.Fatal(e)
			}
			p := prepared(t)
			i := p.intent
			i.Native = nativeCommitment(p)
			for _, kind := range []string{"create_native", "await_authorization", "authorize"} {
				ev := execution.Event{Kind: kind, At: clock(), Binding: i.Binding}
				if kind == "create_native" {
					ev.Intent = &i
				}
				if kind == "authorize" {
					ev.AuthorizationContext = "offline:verified:" + i.Native.Digest
				}
				if _, e = j.Apply(ev); e != nil {
					t.Fatal(e)
				}
			}
			if dispatch {
				if _, e = j.Apply(execution.Event{Kind: "dispatch", At: clock(), Binding: i.Binding}); e != nil {
					t.Fatal(e)
				}
			}
			j.Close()
			j, e = execution.OpenSimulationJournal(dir)
			if e != nil {
				t.Fatal(e)
			}
			defer j.Close()
			calls := 0
			a := NewFixtureAdapter(j, TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) {
				calls++
				return reply(`{"resting":{"oid":7}}`), nil
			}))
			r, e := a.Submit(context.Background(), p, sign(p), clock())
			if dispatch {
				if e == nil || calls != 0 || r.State != execution.Unknown {
					t.Fatal(r, e, calls)
				}
			} else if e != nil || calls != 1 || r.State != execution.Open {
				t.Fatal(r, e, calls)
			}
			other := i
			other.Binding.ClientOrderID = "0x00000000000000000000000000000001"
			if _, e = j.Apply(execution.Event{Kind: "create_native", At: clock(), Binding: other.Binding, Intent: &other}); !errors.Is(e, execution.ErrDuplicate) {
				t.Fatal("nonce reuse", e)
			}
		})
	}
}
func TestConcurrentDispatchAndDefaultDisablement(t *testing.T) {
	j := journal(t)
	p := prepared(t)
	if _, e := NewAdapter(j).Submit(context.Background(), p, sign(p), clock()); !errors.Is(e, ErrDisabled) {
		t.Fatal(e)
	}
	calls := 0
	a := NewFixtureAdapter(j, TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) {
		calls++
		return reply(`{"resting":{"oid":7}}`), nil
	}))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { a.Submit(context.Background(), p, sign(p), clock()) })
	}
	wg.Wait()
	if calls != 1 {
		t.Fatal(calls)
	}
	for _, base := range []string{hip4.TestnetURL, "http://localhost:1234", "http://127.0.0.1:1234/exchange", "http://user@127.0.0.1:1234", "https://127.0.0.1:1234"} {
		if _, e := FixtureHTTPTransport(base); e == nil {
			t.Fatal("public transport allowed", base)
		}
	}
}
func TestOneShotHTTPAndNativeEnvelope(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/exchange" || r.Method != "POST" {
			t.Fatal("bad HTTP")
		}
		var envelope struct {
			Nonce        uint64
			ExpiresAfter uint64
			Action       json.RawMessage
			Signature    Signature
		}
		if json.NewDecoder(r.Body).Decode(&envelope) != nil || envelope.Nonce != uint64(clock().UnixMilli()) || envelope.ExpiresAfter == 0 {
			t.Fatal("bad envelope")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(reply(`{"resting":{"oid":7}}`).Body)
	}))
	defer srv.Close()
	transport, e := FixtureHTTPTransport(srv.URL)
	if e != nil {
		t.Fatal(e)
	}
	a := NewFixtureAdapter(journal(t), transport)
	p := prepared(t)
	r, e := a.Submit(context.Background(), p, sign(p), clock())
	if e != nil || r.State != execution.Open || calls != 1 {
		t.Fatal(r, e, calls)
	}
}

func TestNativeProcessCrash(t *testing.T) {
	if dir := os.Getenv("NATIVE_FIXTURE_CRASH_DIR"); dir != "" {
		j, e := execution.OpenSimulationJournal(dir)
		if e != nil {
			t.Fatal(e)
		}
		p := prepared(t)
		if os.Getenv("NATIVE_FIXTURE_CRASH_POINT") == "before" {
			i := p.intent
			i.Native = nativeCommitment(p)
			for _, kind := range []string{"create_native", "await_authorization", "authorize"} {
				event := execution.Event{Kind: kind, At: clock(), Binding: i.Binding}
				if kind == "create_native" {
					event.Intent = &i
				}
				if kind == "authorize" {
					event.AuthorizationContext = "offline:verified:" + i.Native.Digest
				}
				if _, e = j.Apply(event); e != nil {
					t.Fatal(e)
				}
			}
			os.Exit(0)
		}
		a := NewFixtureAdapter(j, TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) { os.Exit(0); return Response{}, nil }))
		a.Submit(context.Background(), p, sign(p), clock())
		t.Fatal("crash was not injected")
	}
	for _, point := range []string{"before", "after"} {
		t.Run(point, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "native-journal")
			child := exec.Command(os.Args[0], "-test.run=^TestNativeProcessCrash$")
			child.Env = append(os.Environ(), "NATIVE_FIXTURE_CRASH_DIR="+dir, "NATIVE_FIXTURE_CRASH_POINT="+point)
			if output, e := child.CombinedOutput(); e != nil {
				t.Fatal(e, string(output))
			}
			j, e := execution.OpenSimulationJournal(dir)
			if e != nil {
				t.Fatal(e)
			}
			defer j.Close()
			p := prepared(t)
			calls := 0
			a := NewFixtureAdapter(j, TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) {
				calls++
				return reply(`{"resting":{"oid":7}}`), nil
			}))
			r, e := a.Submit(context.Background(), p, sign(p), clock())
			if point == "after" {
				if r.State != execution.Unknown || e == nil || calls != 0 {
					t.Fatal(r, e, calls)
				}
			} else if e != nil || r.State != execution.Open || calls != 1 {
				t.Fatal(r, e, calls)
			}
		})
	}
}
func TestFillWindowAndFeePreparation(t *testing.T) {
	j := journal(t)
	p := prepared(t)
	a := NewFixtureAdapter(j, TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) {
		return reply(`{"resting":{"oid":7}}`), nil
	}))
	r, e := a.Submit(context.Background(), p, sign(p), clock())
	if e != nil {
		t.Fatal(e)
	}
	fill := hip4.NativeFill{Coin: "#629580", Side: "B", Price: "0.1", Quantity: "2", OrderID: 7, TradeID: 9007199254740993, Time: uint64(clock().UnixMilli()), Fee: "0.001", FeeToken: "USDC"}
	total, e := MatchFills(r, hip4.Testnet, hip4.Address(r.Intent.Binding.Owner), []hip4.NativeFill{fill, fill})
	if e != nil || total != "2" {
		t.Fatal(total, e)
	}
	foreign := r
	foreign.Intent.Binding.Provider = "elysium"
	if _, err := MatchFills(foreign, hip4.Testnet, hip4.Address(r.Intent.Binding.Owner), []hip4.NativeFill{fill}); !errors.Is(err, ErrAuthorization) {
		t.Fatal("foreign provider accepted")
	}
	altered := fill
	altered.Quantity = "3"
	if _, e = MatchFills(r, hip4.Testnet, hip4.Address(r.Intent.Binding.Owner), []hip4.NativeFill{fill, altered}); e == nil {
		t.Fatal("conflicting fill accepted")
	}
	if _, e = MatchFills(r, hip4.Mainnet, hip4.Address(r.Intent.Binding.Owner), []hip4.NativeFill{fill}); e == nil {
		t.Fatal("wrong network")
	}
	fee := BuilderProposal{Network: hip4.Testnet, Builder: hip4.Address(r.Intent.Binding.Owner), RequestedTenthsBP: 10, UserCapTenthsBP: 10}
	if fee.ValidatePreview() != nil || fee.Enabled() {
		t.Fatal("bad fee gate")
	}
	fee.UserCapTenthsBP = 9
	if fee.ValidatePreview() == nil {
		t.Fatal("fee cap exceeded")
	}
	fee.Network = hip4.Mainnet
	if fee.ValidatePreview() == nil {
		t.Fatal("mainnet fee assumed")
	}
}

func TestSimulationCannotAuthorizeNativeAndExpiry(t *testing.T) {
	j := journal(t)
	p := prepared(t)
	i := p.intent
	i.Native = nativeCommitment(p)
	if _, e := j.Apply(execution.Event{Kind: "create_native", At: clock(), Binding: i.Binding, Intent: &i}); e != nil {
		t.Fatal(e)
	}
	if _, e := j.Apply(execution.Event{Kind: "await_authorization", At: clock(), Binding: i.Binding}); e != nil {
		t.Fatal(e)
	}
	if _, e := j.Apply(execution.Event{Kind: "authorize", At: clock(), Binding: i.Binding, AuthorizationContext: "simulation:user-confirmed"}); e == nil {
		t.Fatal("simulation marker authenticated native record")
	}
	r, e := j.Apply(execution.Event{Kind: "expire_before_dispatch", At: i.ExpiresAt, Binding: i.Binding})
	if e != nil || r.State != execution.Expired {
		t.Fatal(r, e)
	}
	for _, body := range []string{`{"Status":"ok","response":{}}`, `{"status":"ok","Status":"err","response":{}}`} {
		if _, e := decodeResult([]byte(body), p, r, clock()); e == nil {
			t.Fatal("case-ambiguous response accepted")
		}
	}
}
func FuzzNativeResponse(f *testing.F) {
	f.Add([]byte(`{"status":"ok","response":{"type":"order","data":{"statuses":[{"resting":{"oid":7}}]}}}`))
	f.Add([]byte(`{"status":"err","response":"rejected"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<16 {
			return
		}
		p := prepared(t)
		r := execution.Record{Mode: "offline_native", Intent: p.intent, State: execution.Submitting, Filled: "0"}
		e, err := decodeResult(b, p, r, clock())
		if err == nil && e.Kind != "" {
			if e.Binding != p.intent.Binding {
				t.Fatal("binding changed")
			}
			cmp, err := e.Filled.Cmp("0")
			if err != nil || cmp < 0 {
				t.Fatal("invalid cumulative fill")
			}
			cmp, err = e.Filled.Cmp(p.intent.Quantity)
			if err != nil || cmp > 0 {
				t.Fatal("overfill")
			}
		}
	})
}

func TestJournalTransportIsolation(t *testing.T) {
	for _, a := range []*Adapter{{}, {fixture: true}, {liveTestnet: true}, {fixture: true, liveTestnet: true}} {
		if a.acceptsMode("testnet_native") != (a.liveTestnet && !a.fixture) || a.acceptsMode("offline_native") != (a.fixture && !a.liveTestnet) || a.acceptsMode("") {
			t.Fatal("mode isolation")
		}
	}
}
