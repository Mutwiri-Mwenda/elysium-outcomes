package hyperliquid

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/internal/execution"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

const ProposedTestnetOwner = "0x688cba22ff1d23caf9d885f1b14ac19adef2af52"
const TestnetRulesURL = "https://app.hyperliquid-testnet.xyz/assets/config-B1B1SCNV.js"
const TestnetRulesSHA256 = "8f2fccef388d3746c0aba140b082801469e2e8cbf0c8a4d6f9431eda57cbc600"
const testnetExchange = "https://api.hyperliquid-testnet.xyz/exchange"

var ErrApproval = errors.New("explicit bounded testnet approval required")
var ErrPreflight = errors.New("testnet account, market, rules or collateral preflight failed")

type TestnetPlan struct {
	ID          string       `json:"id"`
	Approved    bool         `json:"approved"`
	Owner       string       `json:"owner"`
	Network     hip4.Network `json:"network"`
	Outcome     string       `json:"outcome"`
	Side        uint8        `json:"side"`
	Price       hip4.Decimal `json:"price"`
	Quantity    hip4.Decimal `json:"quantity"`
	MaxNotional hip4.Decimal `json:"maxNotional"`
	StartsAt    time.Time    `json:"startsAt"`
	EndsAt      time.Time    `json:"endsAt"`
}

func PendingTestnetPlan() TestnetPlan {
	return TestnetPlan{ID: "hip4-first-20261217", Owner: ProposedTestnetOwner, Network: hip4.Testnet, Outcome: "11074", Side: 1, Price: "0.1", Quantity: "100", MaxNotional: "10"}
}
func (p TestnetPlan) validate() error {
	if !regexp.MustCompile(`^[a-zA-Z0-9-]{8,64}$`).MatchString(p.ID) || hip4.Address(p.Owner).Validate() != nil || p.Owner != strings.ToLower(p.Owner) || p.Owner == "0x0000000000000000000000000000000000000000" || p.Network != hip4.Testnet || p.Outcome != "11074" || p.Side != 1 || p.Price != "0.1" || p.Quantity != "100" || p.MaxNotional != "10" {
		return ErrApproval
	}
	if p.Approved && (p.StartsAt.IsZero() || !p.EndsAt.After(p.StartsAt) || p.EndsAt.Sub(p.StartsAt) > 15*time.Minute) {
		return ErrApproval
	}
	return nil
}

// LoadTestnetPlan is local operator configuration, never browser input. A file does not replace maintainer approval.
func LoadTestnetPlan(path string) (TestnetPlan, error) {
	p := PendingTestnetPlan()
	if path == "" {
		return p, nil
	}
	f, e := os.Open(path)
	if e != nil {
		return p, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > 4096 || info.Mode().Perm()&0022 != 0 {
		return p, ErrApproval
	}
	d := json.NewDecoder(io.LimitReader(f, 4097))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || p.Owner != ProposedTestnetOwner {
		return p, ErrApproval
	}
	return p, p.validate()
}
func (p TestnetPlan) allowed(now time.Time) error {
	if p.validate() != nil || !p.Approved || now.Before(p.StartsAt) || !now.Before(p.EndsAt) {
		return ErrApproval
	}
	return nil
}

type TestnetObservation struct {
	AccountMode    string       `json:"accountMode"`
	ObservedAt     time.Time    `json:"observedAt"`
	BookTime       uint64       `json:"bookTime,string"`
	Role           string       `json:"role"`
	AvailableUSDC  hip4.Decimal `json:"availableUSDC"`
	BestAsk        hip4.Decimal `json:"bestAsk"`
	MarketVerified bool         `json:"marketVerified"`
	RulesVerified  bool         `json:"rulesVerified"`
}
type TestnetSource interface {
	StatusReader
	Observe(context.Context, TestnetPlan) (TestnetObservation, error)
}
type TestnetSourceClient struct {
	Client *hip4.Client
	HTTP   *http.Client
}

func (s *TestnetSourceClient) Network() hip4.Network { return s.Client.Network() }
func (s *TestnetSourceClient) NativeOrderStatus(ctx context.Context, owner hip4.Address, id string) (*hip4.NativeOrderStatus, error) {
	return s.Client.NativeOrderStatus(ctx, owner, id)
}
func (s *TestnetSourceClient) Observe(ctx context.Context, p TestnetPlan) (TestnetObservation, error) {
	o := TestnetObservation{AvailableUSDC: "0"}
	if s.Client.Network() != hip4.Testnet {
		return o, ErrPreflight
	}
	snapshot, e := s.Client.OutcomeMeta(ctx)
	if e != nil {
		return o, e
	}
	var meta struct {
		FeeScale json.Number `json:"feeScale"`
		Outcomes []struct {
			Outcome     uint64      `json:"outcome"`
			Name        string      `json:"name"`
			Description string      `json:"description"`
			Quote       string      `json:"quoteToken"`
			Venue       string      `json:"venue"`
			Fee         json.Number `json:"deployerFeeScale"`
			Sides       []struct {
				Name string `json:"name"`
			} `json:"sideSpecs"`
		} `json:"outcomes"`
	}
	if uniqueJSON(snapshot.RawJSON()) != nil || json.Unmarshal(snapshot.RawJSON(), &meta) != nil {
		return o, ErrPreflight
	}
	for _, m := range meta.Outcomes {
		if m.Outcome == 11074 {
			fee := m.Fee.String()
			if fee == "" {
				fee = "0"
			}
			a, ea := hip4.Decimal(meta.FeeScale.String()).Cmp("1")
			b, eb := hip4.Decimal(fee).Cmp("0")
			o.MarketVerified = ea == nil && eb == nil && a == 0 && b == 0 && m.Name == "template:binaryPrice" && m.Description == "perp:BTC|threshold:100000|time:20261231-0000" && m.Quote == "USDC" && m.Venue == "ar" && len(m.Sides) == 2 && m.Sides[1].Name == "template:No"
		}
	}
	o.Role, e = s.Client.NativeAccountRole(ctx, hip4.Address(p.Owner))
	if e != nil {
		return o, e
	}
	o.AccountMode, e = s.Client.NativeAccountAbstraction(ctx, hip4.Address(p.Owner))
	if e != nil {
		return o, e
	}
	balances, e := s.Client.SpotBalances(ctx, hip4.Address(p.Owner))
	if e != nil {
		return o, e
	}
	found := false
	for _, b := range balances.Balances {
		if b.Coin == "USDC" {
			if token, ok := b.Token.Get(); !ok || token != 0 {
				return o, ErrPreflight
			}
			if found {
				return o, ErrPreflight
			}
			found = true
			o.AvailableUSDC, e = b.Total.Sub(b.Hold)
			if e != nil {
				return o, e
			}
		}
	}
	enc, _ := hip4.EncodeOutcome(11074, hip4.Side1)
	book, e := s.Client.OutcomeOrderBook(ctx, enc)
	if e != nil {
		return o, e
	}
	if book != nil {
		o.BookTime = book.Time
		if len(book.Asks()) > 0 {
			o.BestAsk = book.Asks()[0].Price
		}
	}
	client := s.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	indexReq, _ := http.NewRequestWithContext(ctx, "GET", "https://app.hyperliquid-testnet.xyz", nil)
	indexRes, e := client.Do(indexReq)
	if e != nil {
		return o, e
	}
	indexBody, e := io.ReadAll(io.LimitReader(indexRes.Body, 256<<10))
	indexRes.Body.Close()
	if e != nil || indexRes.StatusCode != 200 || !strings.Contains(string(indexBody), "/assets/config-B1B1SCNV.js") {
		return o, ErrPreflight
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", TestnetRulesURL, nil)
	res, e := client.Do(req)
	if e != nil {
		return o, e
	}
	defer res.Body.Close()
	body, e := io.ReadAll(io.LimitReader(res.Body, 3<<20))
	if e != nil {
		return o, e
	}
	digest := sha256.Sum256(body)
	o.RulesVerified = res.StatusCode == 200 && hex.EncodeToString(digest[:]) == TestnetRulesSHA256
	o.ObservedAt = time.Now().UTC()
	return o, nil
}

// ValidateOutcomeGrid applies the pinned official client's outcome precision and minimum, never generic spot precision.
func ValidateOutcomeGrid(price, quantity hip4.Decimal) error {
	p, q := canonical(price.String()), canonical(quantity.String())
	if !regexp.MustCompile(`^0\.[0-9]{1,5}$`).MatchString(p) || !regexp.MustCompile(`^[1-9][0-9]{0,127}$`).MatchString(q) {
		return ErrConstraints
	}
	positive, e := price.Cmp("0")
	if e != nil || positive <= 0 {
		return ErrConstraints
	}
	below, e := price.Cmp("1")
	if e != nil || below >= 0 {
		return ErrConstraints
	}
	n, e := price.Mul(quantity)
	if e != nil {
		return ErrConstraints
	}
	minimum, e := n.Cmp("1")
	if e != nil || minimum < 0 {
		return ErrConstraints
	}
	return nil
}
func ValidateTestnetOrder(i execution.Intent) error {
	if i.Validate() != nil || ValidateOutcomeGrid(i.Price, i.Quantity) != nil || i.Binding.Network != hip4.Testnet || i.Binding.Provider != "hyperliquid" || i.Binding.OutcomeID != "11074" || i.Binding.Side != 1 || i.Direction != "buy" || i.TimeInForce != "Alo" || i.Price != "0.1" || i.Quantity != "100" {
		return ErrConstraints
	}
	// Official outcome client: price grid 1e-5, integer shares, minimum one quote token. This first envelope is narrower.
	n, e := i.Notional()
	if e != nil {
		return e
	}
	low, e := n.Cmp("1")
	if e != nil {
		return e
	}
	high, e := n.Cmp("10")
	if e != nil || low < 0 || high > 0 {
		return ErrConstraints
	}
	return nil
}
func validateObservation(o TestnetObservation, now time.Time) error {
	age := now.Sub(o.ObservedAt)
	if age < 0 || age > 15*time.Second || !o.MarketVerified || !o.RulesVerified || o.Role != "user" || (o.AccountMode != "default" && o.AccountMode != "standard") || o.BookTime > uint64(now.Add(5*time.Second).UnixMilli()) || now.UnixMilli()-int64(o.BookTime) > 30000 {
		return ErrPreflight
	}
	enough, e := o.AvailableUSDC.Cmp("10")
	if e != nil || enough < 0 {
		return ErrPreflight
	}
	ask, e := o.BestAsk.Cmp("0.1")
	if e != nil || ask <= 0 {
		return ErrPreflight
	}
	return nil
}

// testnetHTTP has a fixed HTTPS destination, no proxies, redirects, retries, or pooled-connection replay.
type testnetHTTP struct{ client *http.Client }

func newTestnetHTTP() *testnetHTTP {
	return &testnetHTTP{client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true, MaxResponseHeaderBytes: 16 << 10, ResponseHeaderTimeout: 5 * time.Second}}}
}
func (t *testnetHTTP) Post(ctx context.Context, n hip4.Network, body []byte) (Response, error) {
	if n != hip4.Testnet {
		return Response{}, ErrDisabled
	}
	req, e := http.NewRequestWithContext(ctx, "POST", testnetExchange, strings.NewReader(string(body)))
	if e != nil {
		return Response{}, e
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	res, e := t.client.Do(req)
	if e != nil {
		return Response{}, e
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e != nil || len(b) > 1<<20 {
		return Response{}, ErrUnknown
	}
	return Response{res.StatusCode, b}, nil
}

type TestnetSession struct {
	mu      sync.Mutex
	plan    TestnetPlan
	j       *execution.Journal
	source  TestnetSource
	adapter *Adapter
	now     func() time.Time
}

func NewTestnetSession(p TestnetPlan, j *execution.Journal, source TestnetSource) (*TestnetSession, error) {
	if p.validate() != nil || j == nil || !j.IsTestnet() || source == nil || source.Network() != hip4.Testnet {
		return nil, ErrApproval
	}
	return &TestnetSession{plan: p, j: j, source: source, adapter: &Adapter{journal: j, transport: newTestnetHTTP(), liveTestnet: true}, now: func() time.Time { return time.Now().UTC() }}, nil
}

type TestnetReview struct {
	Record     execution.Record `json:"record"`
	Preview    Preview          `json:"preview"`
	ApprovalID string           `json:"approvalId"`
}

func (s *TestnetSession) Check(ctx context.Context) (TestnetObservation, error) {
	return s.source.Observe(ctx, s.plan)
}
func (s *TestnetSession) Records() ([]execution.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, e := s.j.Records()
	out := []execution.Record{}
	for _, r := range rows {
		if r.Intent.ApprovalID == s.plan.ID {
			out = append(out, r)
		}
	}
	return out, e
}
func (s *TestnetSession) prepared(r execution.Record, cancel bool, now time.Time) (Prepared, error) {
	i := r.Intent
	i.Native = execution.NativeAuthorization{}
	auth := r.Intent.Native
	if cancel {
		auth = r.PreparedCancellation
		i.ExpiresAt = time.UnixMilli(int64(auth.ExpiresAfter)).UTC()
	}
	var p Prepared
	var e error
	if cancel {
		p, e = PrepareCancel(i, "", auth.Nonce, now)
	} else {
		p, e = PrepareOrder(i, auth.Nonce, now)
	}
	if e != nil || nativeCommitment(p) != auth {
		return Prepared{}, ErrAuthorization
	}
	return p, nil
}
func (s *TestnetSession) review(r execution.Record, p Prepared) TestnetReview {
	v := p.Preview()
	v.LiveEnabled = s.plan.allowed(s.now()) == nil
	v.Blocker = ""
	return TestnetReview{r, v, s.plan.ID}
}
func (s *TestnetSession) Prepare(ctx context.Context) (TestnetReview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if e := s.plan.allowed(now); e != nil {
		return TestnetReview{}, e
	}
	rows, e := s.j.Records()
	if e != nil {
		return TestnetReview{}, e
	}
	for _, r := range rows {
		if r.Intent.ApprovalID == s.plan.ID || (r.Intent.Binding.Owner == s.plan.Owner && r.State != execution.Filled && r.State != execution.Cancelled && r.State != execution.Rejected && r.State != execution.Expired) {
			return TestnetReview{}, execution.ErrDuplicate
		}
	}
	o, e := s.source.Observe(ctx, s.plan)
	if e != nil {
		return TestnetReview{}, e
	}
	now = s.now()
	if validateObservation(o, now) != nil || s.plan.allowed(now) != nil {
		return TestnetReview{}, ErrPreflight
	}
	var random [16]byte
	if _, e = rand.Read(random[:]); e != nil {
		return TestnetReview{}, e
	}
	enc, _ := hip4.EncodeOutcome(11074, hip4.Side1)
	asset, _ := enc.Asset()
	expires := now.Add(120 * time.Second)
	if expires.After(s.plan.EndsAt) {
		expires = s.plan.EndsAt
	}
	i := execution.Intent{ApprovalID: s.plan.ID, Binding: execution.Binding{Provider: "hyperliquid", Network: hip4.Testnet, Owner: s.plan.Owner, Signer: s.plan.Owner, OutcomeID: s.plan.Outcome, Side: s.plan.Side, AssetID: strconv.FormatUint(uint64(asset), 10), ClientOrderID: "0x" + hex.EncodeToString(random[:])}, Direction: "buy", TimeInForce: "Alo", Price: s.plan.Price, Quantity: s.plan.Quantity, ExpiresAt: expires}
	if e = ValidateTestnetOrder(i); e != nil {
		return TestnetReview{}, e
	}
	nonce, e := s.j.NextNonce("testnet", s.plan.Owner, uint64(now.UnixMilli()))
	if e != nil {
		return TestnetReview{}, e
	}
	p, e := PrepareOrder(i, nonce, now)
	if e != nil {
		return TestnetReview{}, e
	}
	i.Native = nativeCommitment(p)
	r, e := s.j.Apply(execution.Event{Kind: "create_testnet_native", At: now, Binding: i.Binding, Intent: &i})
	if e != nil {
		return TestnetReview{}, e
	}
	r, e = s.j.Apply(execution.Event{Kind: "await_authorization", At: now, Binding: i.Binding})
	return s.review(r, p), e
}
func (s *TestnetSession) get(id string) (execution.Record, error) {
	r, e := s.j.Get(id)
	if e != nil {
		return r, e
	}
	if r.Mode != "testnet_native" || r.Intent.ApprovalID != s.plan.ID || r.Intent.Binding.Owner != s.plan.Owner || ValidateTestnetOrder(r.Intent) != nil {
		return r, ErrAuthorization
	}
	return r, nil
}
func (s *TestnetSession) Authorize(id string, sig Signature) (TestnetReview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if e := s.plan.allowed(now); e != nil {
		return TestnetReview{}, e
	}
	r, e := s.get(id)
	if e != nil {
		return TestnetReview{}, e
	}
	if r.State != execution.AwaitingAuthorization && r.State != execution.Authorized {
		return TestnetReview{}, execution.ErrDuplicate
	}
	p, e := s.prepared(r, false, now)
	if e != nil || p.Verify(sig, now) != nil {
		return TestnetReview{}, ErrAuthorization
	}
	if r.State == execution.Authorized {
		return s.review(r, p), nil
	}
	r, e = s.j.Apply(execution.Event{Kind: "authorize", At: now, Binding: r.Intent.Binding, AuthorizationContext: "testnet:verified:" + r.Intent.Native.Digest})
	return s.review(r, p), e
}
func (s *TestnetSession) Submit(ctx context.Context, id string, sig Signature) (execution.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if e := s.plan.allowed(now); e != nil {
		return execution.Record{}, e
	}
	r, e := s.get(id)
	if e != nil {
		return r, e
	}
	if r.State != execution.Authorized {
		return r, execution.ErrDuplicate
	}
	p, e := s.prepared(r, false, now)
	if e != nil || p.Verify(sig, now) != nil {
		return r, ErrAuthorization
	}
	o, e := s.source.Observe(ctx, s.plan)
	if e != nil {
		return r, e
	}
	now = s.now()
	if s.plan.allowed(now) != nil || validateObservation(o, now) != nil {
		return r, ErrPreflight
	}
	return s.adapter.Submit(ctx, p, sig, now)
}
func (s *TestnetSession) PrepareCancellation(id string) (TestnetReview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if e := s.plan.allowed(now); e != nil {
		return TestnetReview{}, e
	}
	r, e := s.get(id)
	if e != nil {
		return TestnetReview{}, e
	}
	if r.CancellationAuthorization.Valid() {
		return TestnetReview{}, execution.ErrDuplicate
	}
	if r.State != execution.Open && r.State != execution.PartiallyFilled {
		return TestnetReview{}, execution.ErrInvalid
	}
	if r.PreparedCancellation.Valid() {
		p, e := s.prepared(r, true, now)
		if e == nil {
			return s.review(r, p), nil
		}
	}
	i := r.Intent
	i.Native = execution.NativeAuthorization{}
	i.ExpiresAt = now.Add(120 * time.Second)
	if i.ExpiresAt.After(s.plan.EndsAt) {
		i.ExpiresAt = s.plan.EndsAt
	}
	nonce, e := s.j.NextNonce("testnet", s.plan.Owner, uint64(now.UnixMilli()))
	if e != nil {
		return TestnetReview{}, e
	}
	p, e := PrepareCancel(i, "", nonce, now)
	if e != nil {
		return TestnetReview{}, e
	}
	r, e = s.j.Apply(execution.Event{Kind: "prepare_cancel", At: now, Binding: r.Intent.Binding, Native: nativeCommitment(p)})
	return s.review(r, p), e
}
func (s *TestnetSession) Cancel(ctx context.Context, id string, sig Signature) (execution.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if e := s.plan.allowed(now); e != nil {
		return execution.Record{}, e
	}
	r, e := s.get(id)
	if e != nil {
		return r, e
	}
	p, e := s.prepared(r, true, now)
	if e != nil || p.Verify(sig, now) != nil {
		return r, ErrAuthorization
	}
	return s.adapter.Cancel(ctx, p, sig, now)
}
func (s *TestnetSession) Reconcile(ctx context.Context, id string) (execution.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, e := s.get(id); e != nil {
		return execution.Record{}, e
	}
	return s.adapter.Reconcile(ctx, s.source, id, s.now())
}

// Review restores the original reserved authorization after a page reload without creating another order or nonce.
func (s *TestnetSession) Review(id string) (TestnetReview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.plan.allowed(s.now()); e != nil {
		return TestnetReview{}, e
	}
	r, e := s.get(id)
	if e != nil {
		return TestnetReview{}, e
	}
	if r.State != execution.AwaitingAuthorization && r.State != execution.Authorized {
		return TestnetReview{}, execution.ErrInvalid
	}
	p, e := s.prepared(r, false, s.now())
	if e != nil {
		return TestnetReview{}, e
	}
	return s.review(r, p), nil
}

// Plan returns an immutable copy of the operator-reviewed scope.
func (s *TestnetSession) Plan() TestnetPlan { return s.plan }
