package hyperliquid

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

type sessionSource struct {
	o      TestnetObservation
	status *hip4.NativeOrderStatus
	reads  atomic.Int32
}

func (s *sessionSource) Network() hip4.Network { return hip4.Testnet }
func (s *sessionSource) Observe(context.Context, TestnetPlan) (TestnetObservation, error) {
	s.reads.Add(1)
	return s.o, nil
}
func (s *sessionSource) NativeOrderStatus(context.Context, hip4.Address, string) (*hip4.NativeOrderStatus, error) {
	return s.status, nil
}
func newTestSession(t *testing.T) (*TestnetSession, *sessionSource, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "journal")
	j, e := execution.OpenTestnetJournal(dir)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { j.Close() })
	p := PendingTestnetPlan()
	p.Owner = intent().Binding.Owner
	p.Approved = true
	p.StartsAt = clock().Add(-time.Minute)
	p.EndsAt = clock().Add(10 * time.Minute)
	source := &sessionSource{o: TestnetObservation{ObservedAt: clock(), BookTime: uint64(clock().UnixMilli()), Role: "user", AccountMode: "default", AvailableUSDC: "11", BestAsk: "0.47", MarketVerified: true, RulesVerified: true}}
	s, e := NewTestnetSession(p, j, source)
	if e != nil {
		t.Fatal(e)
	}
	s.now = clock
	return s, source, dir
}
func signatureFor(t *testing.T, s *TestnetSession, r execution.Record, cancel bool) Signature {
	t.Helper()
	p, e := s.prepared(r, cancel, clock())
	if e != nil {
		t.Fatal(e)
	}
	return sign(p)
}
func TestTestnetClosedBeforeApprovalOrFunding(t *testing.T) {
	s, src, _ := newTestSession(t)
	calls := 0
	s.adapter.transport = TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) { calls++; return Response{}, nil })
	s.plan.Approved = false
	if _, e := s.Prepare(context.Background()); !errors.Is(e, ErrApproval) {
		t.Fatal(e)
	}
	if src.reads.Load() != 0 {
		t.Fatal("approval denial must precede authorization preparation")
	}
	s.plan.Approved = true
	src.o.Role = "missing"
	if _, e := s.Prepare(context.Background()); !errors.Is(e, ErrPreflight) {
		t.Fatal(e)
	}
	src.o.Role = "user"
	src.o.AvailableUSDC = "9.999"
	if _, e := s.Prepare(context.Background()); !errors.Is(e, ErrPreflight) {
		t.Fatal(e)
	}
	src.o.AvailableUSDC = "11"
	src.o.RulesVerified = false
	if _, e := s.Prepare(context.Background()); !errors.Is(e, ErrPreflight) {
		t.Fatal(e)
	}
	src.o.RulesVerified = true
	src.o.AccountMode = "portfolioMargin"
	if _, e := s.Prepare(context.Background()); !errors.Is(e, ErrPreflight) {
		t.Fatal(e)
	}
	if calls != 0 {
		t.Fatal("closed gate made an exchange request")
	}
}
func TestTestnetOrderCancelReconcileAndNonceReservations(t *testing.T) {
	s, src, dir := newTestSession(t)
	review, e := s.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	r := review.Record
	id := r.Intent.Binding.ClientOrderID
	if r.Mode != "testnet_native" || r.State != execution.AwaitingAuthorization || r.Intent.Native.Nonce == 0 {
		t.Fatal("unreserved authorization")
	}
	if _, e = s.Prepare(context.Background()); !errors.Is(e, execution.ErrDuplicate) {
		t.Fatal("more than one approved order", e)
	}
	sig := signatureFor(t, s, r, false)
	if _, e = s.Authorize(id, Signature{}); !errors.Is(e, ErrAuthorization) {
		t.Fatal("invalid signature", e)
	}
	if _, e = s.Authorize(id, sig); e != nil {
		t.Fatal(e)
	}
	count := 0
	s.adapter.transport = TransportFunc(func(ctx context.Context, n hip4.Network, b []byte) (Response, error) {
		count++
		if n != hip4.Testnet {
			t.Fatal(n)
		}
		onDisk, e := s.j.Get(id)
		if e != nil {
			t.Fatal(e)
		}
		if count == 1 {
			if onDisk.State != execution.Submitting {
				t.Fatal("dispatch not durable")
			}
			return reply(`{"resting":{"oid":9007199254740993}}`), nil
		}
		if onDisk.State != execution.CancellationPending {
			t.Fatal("cancel not durable")
		}
		return Response{200, []byte(`{"status":"ok","response":{"type":"cancel","data":{"statuses":["success"]}}}`)}, nil
	})
	r, e = s.Submit(context.Background(), id, sig)
	if e != nil || r.State != execution.Open {
		t.Fatal(r, e)
	}
	if _, e = s.Submit(context.Background(), id, sig); !errors.Is(e, execution.ErrDuplicate) {
		t.Fatal("replay", e)
	}
	cancel, e := s.PrepareCancellation(id)
	if e != nil {
		t.Fatal(e)
	}
	if cancel.Preview.Nonce == review.Preview.Nonce {
		t.Fatal("cancel reused nonce")
	}
	// Reserve-before-signing must survive restart; never allocate a fresh cancellation silently.
	if e = s.j.Close(); e != nil {
		t.Fatal(e)
	}
	j, e := execution.OpenTestnetJournal(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	s.j = j
	s.adapter.journal = j
	again, e := s.PrepareCancellation(id)
	if e != nil || again.Preview.Digest != cancel.Preview.Digest {
		t.Fatal("lost cancellation reservation", e)
	}
	cs := signatureFor(t, s, again.Record, true)
	r, e = s.Cancel(context.Background(), id, cs)
	if e != nil || r.State != execution.CancellationPending {
		t.Fatal(r, e)
	}
	if _, e = s.Cancel(context.Background(), id, cs); e == nil || count != 2 {
		t.Fatal("cancel replay", e, count)
	}
	original := hip4.Some(r.Intent.Quantity)
	cloid := hip4.Some(id)
	src.status = &hip4.NativeOrderStatus{Status: "order"}
	src.status.Order.Order = hip4.NativeOrder{Coin: "#110741", Side: "B", Price: "0.1", Remaining: "80", ID: 9007199254740993, Original: original, ClientID: cloid}
	src.status.Order.Status = "canceled"
	r, e = s.Reconcile(context.Background(), id)
	if e != nil || r.State != execution.Cancelled || r.Filled != "20" {
		t.Fatal("racing fill lost", r, e)
	}
}
func TestTestnetAmbiguousResponseAndRecoveryNeverResubmit(t *testing.T) {
	s, src, dir := newTestSession(t)
	review, e := s.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	id := review.Record.Intent.Binding.ClientOrderID
	sig := signatureFor(t, s, review.Record, false)
	if _, e = s.Authorize(id, sig); e != nil {
		t.Fatal(e)
	}
	calls := 0
	s.adapter.transport = TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) {
		calls++
		return Response{}, context.DeadlineExceeded
	})
	r, e := s.Submit(context.Background(), id, sig)
	if !errors.Is(e, ErrUnknown) || r.State != execution.Unknown || calls != 1 {
		t.Fatal(r, e, calls)
	}
	if _, e = s.Submit(context.Background(), id, sig); !errors.Is(e, execution.ErrDuplicate) || calls != 1 {
		t.Fatal("ambiguous retry", e)
	}
	s.j.Close()
	j, e := execution.OpenTestnetJournal(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	s.j = j
	s.adapter.journal = j
	src.status = &hip4.NativeOrderStatus{Status: "unknownOid"}
	r, e = s.Reconcile(context.Background(), id)
	if !errors.Is(e, ErrUnknown) || r.State != execution.Unknown {
		t.Fatal("absence treated as rejection", r, e)
	}
	if _, e = s.Prepare(context.Background()); !errors.Is(e, execution.ErrDuplicate) {
		t.Fatal("recovery replaced order", e)
	}
}
func TestTestnetConcurrentPrepareAndImmutableIdentity(t *testing.T) {
	s, _, _ := newTestSession(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for k := 0; k < 8; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := s.Prepare(context.Background()); e == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if success != 1 {
		t.Fatal(success)
	}
	rows, e := s.Records()
	if e != nil || len(rows) != 1 {
		t.Fatal(rows, e)
	}
	i := rows[0].Intent
	for _, change := range []func(*execution.Intent){func(i *execution.Intent) { i.Binding.Network = hip4.Mainnet }, func(i *execution.Intent) { i.Price = "0.10001" }, func(i *execution.Intent) { i.Quantity = "100.5" }, func(i *execution.Intent) { i.TimeInForce = "Ioc" }, func(i *execution.Intent) { i.Binding.Side = 0 }} {
		altered := i
		change(&altered)
		if ValidateTestnetOrder(altered) == nil {
			t.Fatal("altered envelope accepted")
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestTestnetTransportFixedDestinationNoRetryRedirectOrMainnet(t *testing.T) {
	calls := 0
	transport := newTestnetHTTP()
	transport.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != testnetExchange || r.Method != "POST" || r.GetBody != nil {
			t.Fatal("mutable or replayable destination")
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://api.hyperliquid.xyz/exchange"}}, Body: io.NopCloser(strings.NewReader("redirect")), Request: r}, nil
	})
	if _, e := transport.Post(context.Background(), hip4.Mainnet, []byte("{}")); !errors.Is(e, ErrDisabled) || calls != 0 {
		t.Fatal(e, calls)
	}
	res, e := transport.Post(context.Background(), hip4.Testnet, []byte("{}"))
	if e != nil || res.StatusCode != 302 || calls != 1 {
		t.Fatal(res, e, calls)
	}
	transport.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { calls++; return nil, context.DeadlineExceeded })
	if _, e = transport.Post(context.Background(), hip4.Testnet, []byte("{}")); e == nil || calls != 2 {
		t.Fatal("retry", e, calls)
	}
	b, _ := json.Marshal(PendingTestnetPlan())
	if strings.Contains(string(b), `"approved":true`) {
		t.Fatal("default authorized")
	}
}

func TestTestnetCrashMarkerAndOfflineJournalIsolation(t *testing.T) {
	s, _, dir := newTestSession(t)
	review, e := s.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	r := review.Record
	sig := signatureFor(t, s, r, false)
	if _, e = s.Authorize(r.Intent.Binding.ClientOrderID, sig); e != nil {
		t.Fatal(e)
	}
	if _, e = s.j.Apply(execution.Event{Kind: "dispatch", At: clock(), Binding: r.Intent.Binding}); e != nil {
		t.Fatal(e)
	}
	s.j.Close()
	j, e := execution.OpenTestnetJournal(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	restored, e := j.Get(r.Intent.Binding.ClientOrderID)
	if e != nil || restored.State != execution.Unknown {
		t.Fatal(restored, e)
	}
	offline := journal(t)
	if _, e = NewTestnetSession(s.plan, offline, s.source); !errors.Is(e, ErrApproval) {
		t.Fatal("offline evidence promoted", e)
	}
}

func TestOfficialOutcomeGridAndMinimum(t *testing.T) {
	for _, tc := range []struct {
		p, q  string
		valid bool
	}{{"0.00001", "100000", true}, {"0.99999", "2", true}, {"0.1", "10", true}, {"0.10000", "10.000", true}, {"0.1", "9", false}, {"0.000001", "1000000", false}, {"0.1", "10.5", false}, {"0", "100", false}, {"1", "100", false}} {
		if got := ValidateOutcomeGrid(hip4.Decimal(tc.p), hip4.Decimal(tc.q)) == nil; got != tc.valid {
			t.Errorf("%s x %s valid=%v", tc.p, tc.q, got)
		}
	}
}

func TestTestnetCancelAmbiguityCannotResetCancellationBudget(t *testing.T) {
	s, src, _ := newTestSession(t)
	v, e := s.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	id := v.Record.Intent.Binding.ClientOrderID
	sig := signatureFor(t, s, v.Record, false)
	s.Authorize(id, sig)
	calls := 0
	s.adapter.transport = TransportFunc(func(context.Context, hip4.Network, []byte) (Response, error) {
		calls++
		if calls == 1 {
			return reply(`{"resting":{"oid":42}}`), nil
		}
		return Response{}, context.DeadlineExceeded
	})
	if _, e = s.Submit(context.Background(), id, sig); e != nil {
		t.Fatal(e)
	}
	c, e := s.PrepareCancellation(id)
	if e != nil {
		t.Fatal(e)
	}
	cs := signatureFor(t, s, c.Record, true)
	if _, e = s.Cancel(context.Background(), id, cs); !errors.Is(e, ErrUnknown) {
		t.Fatal(e)
	}
	src.status = &hip4.NativeOrderStatus{Status: "order"}
	src.status.Order.Status = "open"
	src.status.Order.Order = hip4.NativeOrder{Coin: "#110741", Side: "B", Price: "0.1", Remaining: "100", ID: 42, Original: hip4.Some(hip4.Decimal("100")), ClientID: hip4.Some(id)}
	r, e := s.Reconcile(context.Background(), id)
	if e != nil || r.State != execution.Open {
		t.Fatal(r, e)
	}
	if _, e = s.PrepareCancellation(id); !errors.Is(e, execution.ErrDuplicate) {
		t.Fatal("cancel budget reset after unknown", e)
	}
	if _, e = s.Cancel(context.Background(), id, cs); !errors.Is(e, execution.ErrDuplicate) || calls != 2 {
		t.Fatal("cancel replayed", e, calls)
	}
}

func TestTestnetBudgetIsAtomicAcrossSessionInstances(t *testing.T) {
	first, src, _ := newTestSession(t)
	second, e := NewTestnetSession(first.plan, first.j, src)
	if e != nil {
		t.Fatal(e)
	}
	second.now = func() time.Time { return clock().Add(time.Second) }
	var wg sync.WaitGroup
	var successes atomic.Int32
	for _, s := range []*TestnetSession{first, second} {
		wg.Add(1)
		go func(s *TestnetSession) {
			defer wg.Done()
			if _, e := s.Prepare(context.Background()); e == nil {
				successes.Add(1)
			}
		}(s)
	}
	wg.Wait()
	rows, e := first.j.Records()
	if e != nil || len(rows) != 1 || successes.Load() != 1 {
		t.Fatal(rows, e, successes.Load())
	}
}
