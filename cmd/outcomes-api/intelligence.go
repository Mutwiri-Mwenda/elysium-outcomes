package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	h "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"golang.org/x/time/rate"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const scannerUniverse = 8 // per network, side zero only: never sum complementary liquidity
const scannerConcurrent = 4
const signalLimit = 96
const ledgerLimit = 8 << 20

type intelligenceObservation struct {
	Time       string            `json:"time"`
	ReceivedAt time.Time         `json:"receivedAt"`
	Metrics    map[string]string `json:"metrics"`
	Book       map[string]any    `json:"book"`
}
type intelligenceRow struct {
	Market   market                    `json:"market"`
	Encoding string                    `json:"encoding"`
	Side     string                    `json:"side"`
	Network  h.Network                 `json:"network"`
	Fresh    bool                      `json:"fresh"`
	State    string                    `json:"state"`
	Latest   *intelligenceObservation  `json:"latest"`
	History  []intelligenceObservation `json:"history"`
	Movement string                    `json:"movement,omitempty"`
}
type relatedSignalEvidence struct {
	Outcome     string                  `json:"outcome"`
	Question    string                  `json:"question"`
	Observation intelligenceObservation `json:"observation"`
}
type marketSignal struct {
	RelatedEvidence []relatedSignalEvidence   `json:"relatedEvidence,omitempty"`
	Source          string                    `json:"source"`
	ID              string                    `json:"id"`
	Network         h.Network                 `json:"network"`
	Outcome         string                    `json:"outcome"`
	Side            string                    `json:"side"`
	Market          market                    `json:"market"`
	Type            string                    `json:"type"`
	Headline        string                    `json:"headline"`
	Explanation     string                    `json:"explanation"`
	Risk            string                    `json:"risk"`
	Formula         string                    `json:"formula"`
	CreatedAt       time.Time                 `json:"createdAt"`
	EvaluateAt      time.Time                 `json:"evaluateAt"`
	Reference       intelligenceObservation   `json:"reference"`
	Trigger         intelligenceObservation   `json:"trigger"`
	Status          string                    `json:"status"`
	Evaluation      *intelligenceObservation  `json:"evaluation,omitempty"`
	Subsequent      []intelligenceObservation `json:"subsequent"`
	Performance     string                    `json:"performance,omitempty"`
}
type signalThresholds struct{ MomentumPP, DepthPercent, SpreadBPS, ImbalancePercent, ConcentrationPercent, SlippageBPS, RelatedDeviationPP string }

func defaultSignalThresholds() signalThresholds {
	return signalThresholds{"2", "25", "100", "60", "50", "100", "5"}
}

type intelligenceService struct {
	sourceKind    string
	mu            sync.Mutex
	rows          map[string]intelligenceRow
	signals       []marketSignal
	catalogues    map[h.Network][]market
	selected      map[h.Network][]string
	now           func() time.Time
	lastScan      time.Time
	lastError     string
	historyError  string
	fixture       bool
	thresholds    signalThresholds
	dir           string
	lock          *os.File
	researchLimit *rate.Limiter
	provider      researchProvider
}

func configuredThresholds() (signalThresholds, error) {
	t := defaultSignalThresholds()
	if raw := os.Getenv("KATARET_SCANNER_THRESHOLDS"); raw != "" {
		if len(raw) > 1024 {
			return t, fmt.Errorf("threshold configuration too large")
		}
		d := json.NewDecoder(strings.NewReader(raw))
		d.DisallowUnknownFields()
		if e := d.Decode(&t); e != nil {
			return t, e
		}
	}
	for _, v := range []string{t.MomentumPP, t.DepthPercent, t.SpreadBPS, t.ImbalancePercent, t.ConcentrationPercent, t.SlippageBPS, t.RelatedDeviationPP} {
		if len(v) > 32 || h.Decimal(v).Validate() != nil || ix(v).Sign() <= 0 || ix(v).Cmp(ix("100000")) > 0 {
			return t, fmt.Errorf("invalid signal threshold")
		}
	}
	return t, nil
}
func newIntelligence(fixture bool) *intelligenceService {
	return &intelligenceService{sourceKind: func() string {
		if fixture {
			return "historical_fixture"
		}
		return "hyperliquid_public_quotes"
	}(), rows: map[string]intelligenceRow{}, signals: []marketSignal{}, catalogues: map[h.Network][]market{}, selected: map[h.Network][]string{}, now: time.Now, fixture: fixture, thresholds: defaultSignalThresholds(), researchLimit: rate.NewLimiter(rate.Every(5*time.Second), 2)}
}
func (s *intelligenceService) open(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, e := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return fmt.Errorf("signal ledger already owned")
	}
	s.lock = f
	s.dir = dir
	raw, e := os.ReadFile(filepath.Join(dir, "signals.json"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if len(raw) > ledgerLimit {
		return fmt.Errorf("signal ledger exceeds bound")
	}
	if e = json.Unmarshal(raw, &s.signals); e != nil {
		return fmt.Errorf("invalid signal ledger")
	}
	if len(s.signals) > signalLimit {
		return fmt.Errorf("signal count exceeds bound")
	}
	ids := map[string]bool{}
	for _, v := range s.signals {
		if v.ID != signalIdentity(v.Network, v.Outcome, v.Type, v.Trigger.Time) || ids[v.ID] || (v.Network != h.Mainnet && v.Network != h.Testnet) || v.Side != "0" {
			return fmt.Errorf("invalid signal identity")
		}
		ids[v.ID] = true
	}
	return nil
}
func (s *intelligenceService) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock != nil {
		syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
		s.lock.Close()
		s.lock = nil
	}
}
func (s *intelligenceService) persist(next []marketSignal) error {
	if s.dir == "" {
		s.signals = next
		return nil
	}
	if s.lock == nil {
		return fmt.Errorf("ledger closed")
	}
	raw, e := json.Marshal(next)
	if e != nil {
		return e
	}
	if len(raw) > ledgerLimit {
		return fmt.Errorf("signal storage capacity reached")
	}
	f, e := os.CreateTemp(s.dir, ".signals-")
	if e != nil {
		return e
	}
	path := f.Name()
	defer os.Remove(path)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(raw)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e == nil {
		e = os.Rename(path, filepath.Join(s.dir, "signals.json"))
	}
	if e == nil {
		d, err := os.Open(s.dir)
		if err != nil {
			return err
		}
		e = d.Sync()
		d.Close()
	}
	if e == nil {
		s.signals = next
	}
	return e
}
func signalIdentity(network h.Network, id, kind, stamp string) string {
	sum := sha256.Sum256([]byte(string(network) + ":" + id + ":0:" + kind + ":" + stamp))
	return hex.EncodeToString(sum[:16])
}
func ix(a string) *big.Rat {
	v, ok := new(big.Rat).SetString(a)
	if !ok {
		return new(big.Rat)
	}
	return v
}
func ival(v *big.Rat) string {
	d := new(big.Int).Set(v.Denom())
	two, five := big.NewInt(2), big.NewInt(5)
	n2, n5 := 0, 0
	for new(big.Int).Mod(d, two).Sign() == 0 {
		d.Div(d, two)
		n2++
	}
	for new(big.Int).Mod(d, five).Sign() == 0 {
		d.Div(d, five)
		n5++
	}
	scale := max(n2, n5)
	if d.Cmp(big.NewInt(1)) != 0 {
		scale = 128
	}
	return v.FloatString(scale)
}
func idelta(a, b string) string { return ival(new(big.Rat).Sub(ix(a), ix(b))) }
func imul(a, b string) string   { return ival(new(big.Rat).Mul(ix(a), ix(b))) }
func iratio(a, b string) string {
	if ix(b).Sign() == 0 {
		return ""
	}
	return ival(new(big.Rat).Quo(ix(a), ix(b)))
}
func iabs(a string) string { return ival(new(big.Rat).Abs(ix(a))) }
func ige(a, b string) bool { return ix(a).Cmp(ix(b)) >= 0 }
func proportionAtLeast(a, b, threshold string) bool {
	if ix(b).Sign() <= 0 {
		return false
	}
	return new(big.Rat).Mul(ix(a), ix("100")).Cmp(new(big.Rat).Mul(ix(b), ix(threshold))) >= 0
}
func exactSpread(m map[string]string) *big.Rat {
	if ix(m["midpoint"]).Sign() <= 0 {
		return new(big.Rat)
	}
	return new(big.Rat).Mul(new(big.Rat).Quo(ix(m["spread"]), ix(m["midpoint"])), ix("10000"))
}
func exactBuySlippage(book h.OrderBook) *big.Rat {
	best, e := book.BestAsk()
	if e != nil || ix(string(best.Price)).Sign() <= 0 {
		return nil
	}
	remaining := new(big.Rat).Quo(ix("100"), ix(string(best.Price)))
	filled, cost := new(big.Rat), new(big.Rat)
	levels := append([]h.BookLevel(nil), book.Asks()...)
	sort.Slice(levels, func(i, j int) bool { return ix(string(levels[i].Price)).Cmp(ix(string(levels[j].Price))) < 0 })
	for _, l := range levels {
		take := ix(string(l.Quantity))
		if take.Cmp(remaining) > 0 {
			take.Set(remaining)
		}
		filled.Add(filled, take)
		cost.Add(cost, new(big.Rat).Mul(take, ix(string(l.Price))))
		remaining.Sub(remaining, take)
	}
	if filled.Sign() == 0 {
		return nil
	}
	vwap := new(big.Rat).Quo(cost, filled)
	delta := new(big.Rat).Sub(vwap, ix(string(best.Price)))
	return new(big.Rat).Mul(new(big.Rat).Quo(delta, ix(string(best.Price))), ix("10000"))
}
func imin(a, b string) string {
	if ige(a, b) {
		return b
	}
	return a
}
func metricsFor(book h.OrderBook) (map[string]string, error) {
	if len(book.Levels[0]) > 20 || len(book.Levels[1]) > 20 {
		return nil, fmt.Errorf("unsupported book level bound")
	}
	for _, side := range book.Levels {
		for _, l := range side {
			if len(l.Price) > 128 || len(l.Quantity) > 128 || l.Price.Validate() != nil || l.Quantity.Validate() != nil || !ige(string(l.Price), "0") || ix(string(l.Price)).Cmp(ix("1")) > 0 || !ige(string(l.Quantity), "0") {
				return nil, fmt.Errorf("invalid financial book")
			}
		}
	}
	data := bookData(book)
	m := map[string]string{}
	for _, k := range []string{"bestBid", "bestAsk", "midpoint", "spread", "bidDepth", "askDepth", "bidNotional", "askNotional"} {
		if v, ok := data[k]; ok {
			m[k] = fmt.Sprint(v)
		}
	}
	m["bookState"] = data["bookState"].(string)
	total := new(big.Rat).Add(ix(m["bidDepth"]), ix(m["askDepth"]))
	if total.Sign() > 0 {
		m["imbalance"] = imul(iratio(idelta(m["bidDepth"], m["askDepth"]), ival(total)), "100")
		largest := "0"
		for _, side := range book.Levels {
			for _, l := range side {
				if ige(string(l.Quantity), largest) {
					largest = string(l.Quantity)
				}
			}
		}
		m["largestQuantity"] = largest
		m["totalQuantity"] = ival(total)
		m["concentration"] = imul(iratio(largest, ival(total)), "100")
	}
	if m["bookState"] != "two-sided" {
		delete(m, "midpoint")
		return m, nil
	}
	if ix(m["midpoint"]).Sign() > 0 {
		m["spreadBps"] = imul(iratio(m["spread"], m["midpoint"]), "10000")
	}
	if ix(m["bestAsk"]).Sign() > 0 {
		qty := new(big.Rat).Quo(ix("100"), ix(m["bestAsk"]))
		remaining := new(big.Rat).Set(qty)
		filled := new(big.Rat)
		cost := new(big.Rat)
		asks := append([]h.BookLevel(nil), book.Asks()...)
		sort.Slice(asks, func(i, j int) bool { return ix(string(asks[i].Price)).Cmp(ix(string(asks[j].Price))) < 0 })
		for _, l := range asks {
			take := new(big.Rat).Set(ix(string(l.Quantity)))
			if take.Cmp(remaining) > 0 {
				take.Set(remaining)
			}
			filled.Add(filled, take)
			cost.Add(cost, new(big.Rat).Mul(take, ix(string(l.Price))))
			remaining.Sub(remaining, take)
		}
		m["referenceFilled"] = ival(filled)
		m["referenceUnfilled"] = ival(remaining)
		if filled.Sign() > 0 {
			vwap := new(big.Rat).Quo(cost, filled)
			m["referenceVWAP"] = ival(vwap)
			m["slippageBps"] = imul(iratio(idelta(ival(vwap), m["bestAsk"]), m["bestAsk"]), "10000")
		}
		// Score is available only for a complete 100 quote-unit displayed buy reference.
		if remaining.Sign() == 0 && m["spreadBps"] != "" && m["concentration"] != "" && m["slippageBps"] != "" {
			spread := idelta("1", imin(iratio(m["spreadBps"], "1000"), "1"))
			slip := idelta("1", imin(iratio(m["slippageBps"], "1000"), "1"))
			conc := idelta("1", iratio(m["concentration"], "100"))
			score := new(big.Rat).Add(ix(imul(spread, "40")), ix(imul(slip, "40")))
			score.Add(score, ix(imul(conc, "20")))
			m["quality"] = ival(score)
		}
	}
	return m, nil
}
func rowKey(n h.Network, id string) string { return string(n) + ":" + id }
func (s *intelligenceService) ingest(n h.Network, m market, o h.MarketObservation, controlled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	id, e := strconv.ParseUint(m.ID, 10, 64)
	if e != nil || strconv.FormatUint(id, 10) != m.ID {
		return fmt.Errorf("invalid market")
	}
	enc, e := h.EncodeOutcome(h.OutcomeID(id), 0)
	if e != nil {
		return e
	}
	coin, _ := enc.Coin()
	if o.Book.Network != n || o.Book.Coin != coin || !o.Fresh || now.Sub(o.ReceivedAt) > 15*time.Second || o.ReceivedAt.After(now.Add(2*time.Second)) || o.Book.Time > uint64(now.Add(2*time.Second).UnixMilli()) || o.Book.Time < uint64(now.Add(-15*time.Second).UnixMilli()) {
		return fmt.Errorf("stale or mismatched observation")
	}
	metrics, e := metricsFor(o.Book)
	if quote, ok := m.Quote.Get(); !ok || quote != "USDC" {
		delete(metrics, "quality")
	}
	if e != nil {
		return e
	}
	key := rowKey(n, m.ID)
	row := s.rows[key]
	if row.Latest != nil {
		old, _ := strconv.ParseUint(row.Latest.Time, 10, 64)
		if o.Book.Time <= old {
			return nil
		}
		if o.ReceivedAt.Sub(row.Latest.ReceivedAt) < 5*time.Second {
			return nil
		}
	}
	row.Market = m
	row.Network = n
	row.Side = "0"
	row.Encoding = strconv.FormatUint(uint64(enc), 10)
	row.State = "observed"
	row.Fresh = true
	current := intelligenceObservation{strconv.FormatUint(o.Book.Time, 10), o.ReceivedAt, metrics, bookData(o.Book)}
	row.Latest = &current
	row.History = append(row.History, current)
	if len(row.History) > 64 {
		row.History = row.History[len(row.History)-64:]
	}
	s.lastScan = now
	if len(s.rows) >= 16 && s.rows[key].Market.ID == "" {
		return fmt.Errorf("scanner observation capacity reached")
	}
	var reference *intelligenceObservation
	for i := range row.History {
		dt := current.ReceivedAt.Sub(row.History[i].ReceivedAt)
		if dt >= 10*time.Second && dt <= 5*time.Minute {
			copy := row.History[i]
			reference = &copy
			break
		}
	}
	next := make([]marketSignal, 0, signalLimit)
	for _, sig := range s.signals {
		if now.Sub(sig.CreatedAt) > 7*24*time.Hour {
			continue
		}
		if sig.Status == "active" && now.Sub(sig.CreatedAt) > 24*time.Hour {
			sig.Status = "expired"
		}
		if sig.Network == n && sig.Outcome == m.ID && sig.Status == "active" {
			if len(sig.Subsequent) < 8 {
				sig.Subsequent = append(append([]intelligenceObservation(nil), sig.Subsequent...), current)
			}
			if !now.Before(sig.EvaluateAt) {
				sig.Status = "resolved"
				eval := current
				sig.Evaluation = &eval
				if sig.Reference.Metrics["midpoint"] != "" && metrics["midpoint"] != "" && ix(sig.Reference.Metrics["midpoint"]).Sign() > 0 {
					sig.Performance = imul(iratio(idelta(metrics["midpoint"], sig.Reference.Metrics["midpoint"]), sig.Reference.Metrics["midpoint"]), "100")
				}
			}
		}
		if sig.Status == "active" && now.Sub(sig.CreatedAt) > 24*time.Hour {
			sig.Status = "expired"
		}
		next = append(next, sig)
	}
	if reference != nil {
		prev := reference.Metrics
		row.Movement = imul(idelta(metrics["midpoint"], prev["midpoint"]), "100")
		if metrics["midpoint"] == "" || prev["midpoint"] == "" {
			row.Movement = ""
		}
		var relatedEvidence []relatedSignalEvidence
		trigger := func(kind, headline, formula string) {
			for _, v := range next {
				if v.Network == n && v.Outcome == m.ID && v.Type == kind && now.Sub(v.CreatedAt) < 30*time.Minute {
					return
				}
			}
			generated := 0
			for _, v := range next {
				if v.Network == n && v.Outcome == m.ID && now.Sub(v.CreatedAt) < 5*time.Minute {
					generated++
				}
			}
			if generated >= 3 {
				return
			}
			if len(next) >= signalLimit {
				next = next[1:]
			}
			sig := marketSignal{RelatedEvidence: func() []relatedSignalEvidence {
				if kind == "related-discrepancy" {
					return relatedEvidence
				}
				return nil
			}(), Source: s.sourceKind, ID: signalIdentity(n, m.ID, kind, current.Time), Network: n, Outcome: m.ID, Side: "0", Market: m, Type: kind, Headline: headline, Explanation: formula + ". Based only on the observed side-zero book.", Risk: "Displayed liquidity can disappear. Quotes are indicative; fees and execution costs may differ. This is an analytical observation, not a directional recommendation.", Formula: formula, CreatedAt: now, EvaluateAt: now.Add(30 * time.Minute), Reference: *reference, Trigger: current, Status: "active", Subsequent: []intelligenceObservation{}}
			next = append(next, sig)
		}
		if row.Movement != "" && ige(iabs(row.Movement), s.thresholds.MomentumPP) {
			trigger("momentum", "Recorded probability moved "+row.Movement+" percentage points", "abs(100 × (current midpoint − reference midpoint)) ≥ "+s.thresholds.MomentumPP+" pp")
		}
		totalNow := ival(new(big.Rat).Add(ix(metrics["bidNotional"]), ix(metrics["askNotional"])))
		totalBefore := ival(new(big.Rat).Add(ix(prev["bidNotional"]), ix(prev["askNotional"])))
		if ix(totalBefore).Sign() > 0 {
			if proportionAtLeast(idelta(totalNow, totalBefore), totalBefore, s.thresholds.DepthPercent) {
				trigger("liquidity-increase", "Displayed liquidity increased", "Displayed bid + ask notional rose ≥ "+s.thresholds.DepthPercent+"%")
			}
			if proportionAtLeast(idelta(totalBefore, totalNow), totalBefore, s.thresholds.DepthPercent) {
				trigger("liquidity-withdrawal", "Displayed liquidity withdrawn", "Displayed bid + ask notional fell ≥ "+s.thresholds.DepthPercent+"%")
			}
		}
		if metrics["spreadBps"] != "" && prev["spreadBps"] != "" {
			change := new(big.Rat).Sub(exactSpread(metrics), exactSpread(prev))
			if change.Cmp(ix(s.thresholds.SpreadBPS)) >= 0 {
				trigger("spread-expansion", "Observed spread widened", "Relative spread increased ≥ "+s.thresholds.SpreadBPS+" bps")
			}
			if new(big.Rat).Neg(change).Cmp(ix(s.thresholds.SpreadBPS)) >= 0 {
				trigger("spread-compression", "Observed spread tightened", "Relative spread decreased ≥ "+s.thresholds.SpreadBPS+" bps")
			}
		}
		if metrics["bookState"] == "two-sided" && metrics["imbalance"] != "" && proportionAtLeast(iabs(idelta(metrics["bidDepth"], metrics["askDepth"])), metrics["totalQuantity"], s.thresholds.ImbalancePercent) {
			trigger("imbalance", "Uneven displayed book depth", "abs((bid quantity − ask quantity) / total quantity × 100) ≥ "+s.thresholds.ImbalancePercent+"%")
		}
		if metrics["concentration"] != "" && proportionAtLeast(metrics["largestQuantity"], metrics["totalQuantity"], s.thresholds.ConcentrationPercent) {
			trigger("concentration", "Displayed liquidity is concentrated", "Largest displayed level / total displayed quantity ≥ "+s.thresholds.ConcentrationPercent+"%")
		}
		if slip := exactBuySlippage(o.Book); metrics["bookState"] == "two-sided" && slip != nil && slip.Cmp(ix(s.thresholds.SlippageBPS)) >= 0 {
			trigger("high-slippage", "High displayed execution cost", "100 quote-unit buy-reference slippage ≥ "+s.thresholds.SlippageBPS+" bps; partial fills may apply")
		}
		if metrics["bookState"] != prev["bookState"] {
			trigger("quality-change", "Observed book structure changed", prev["bookState"]+" → "+metrics["bookState"])
		}
		if m.Catalyst != nil && m.Catalyst.Time.After(now) && m.Catalyst.Time.Sub(now) <= 24*time.Hour {
			trigger("catalyst", "Verified upcoming reference event", m.Catalyst.Kind+" within 24h; not confirmed settlement")
		}
		if evidence, sum, ok := s.relatedDiscrepancy(row, now); ok {
			relatedEvidence = evidence
			trigger("related-discrepancy", "Related policy-outcome midpoint sum differs from one", "Verified policyRateDecision named-role midpoint sum = "+sum+"; absolute deviation ≥ "+s.thresholds.RelatedDeviationPP+" pp. Analytical discrepancy only; execution costs, fallback and fills are not established")
		}
		// Unusual activity is source timestamp cadence, never an inferred trade count.
		if len(row.History) >= 12 {
			count := 0
			for _, p := range row.History {
				if current.ReceivedAt.Sub(p.ReceivedAt) <= time.Minute {
					count++
				}
			}
			if count >= 12 {
				trigger("quote-activity", "Frequent sampled quote observations", "At least 12 distinct sampled source timestamps within 60 seconds; not executed trades")
			}
		}
	}
	s.rows[key] = row
	if e := s.persist(next); e != nil {
		s.lastError = "Signal persistence unavailable; no new signals published"
		return e
	}
	s.lastError = ""
	return nil
}

func (s *intelligenceService) snapshot(n h.Network) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	rows := []intelligenceRow{}
	fresh := 0
	for _, row := range s.rows {
		if row.Network != n {
			continue
		}
		row.Fresh = row.Latest != nil && now.Sub(row.Latest.ReceivedAt) <= 15*time.Second
		if row.Latest != nil {
			stamp, _ := strconv.ParseUint(row.Latest.Time, 10, 64)
			row.Fresh = row.Fresh && stamp >= uint64(now.Add(-15*time.Second).UnixMilli()) && stamp <= uint64(now.Add(2*time.Second).UnixMilli())
		}
		row.State = "stale"
		if row.Fresh {
			row.State = "fresh"
			fresh++
		}
		if s.fixture {
			row.State = "historical fixture"
			row.Fresh = false
		}
		row.History = append([]intelligenceObservation(nil), row.History...)
		for i := range row.History {
			row.History[i].Book = nil
		} // Historical metrics suffice for charts; full triggering books remain in ledger.
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Market.ID < rows[j].Market.ID })
	signals := []marketSignal{}
	for _, sig := range s.signals {
		if sig.Network == n && now.Sub(sig.CreatedAt) <= 7*24*time.Hour {
			signals = append(signals, sig)
		}
	}
	return map[string]any{"sourceKind": s.sourceKind, "rows": rows, "signals": signals, "lastScan": s.lastScan, "catalogueCount": len(s.catalogues[n]), "selected": s.selected[n], "observed": len(rows), "fresh": fresh, "maxTrackedPerNetwork": scannerUniverse, "concurrentPerNetwork": scannerConcurrent, "sampleSeconds": 5, "rotationSeconds": 120, "historyPoints": 64, "signalLimit": signalLimit, "retentionDays": 7, "persistenceError": s.lastError, "historyError": s.historyError, "thresholds": s.thresholds, "provider": "hyperliquid", "scope": "bounded observed side-zero books; not the whole market", "ai": s.providerStatus(), "execution": "disabled"}
}
func (s *intelligenceService) run(ctx context.Context, a api) {
	var subscriptions []marketFeedSubscription
	defer func() {
		for _, sub := range subscriptions {
			sub.Close()
		}
	}()
	type selectedBook struct {
		m   market
		n   h.Network
		sub marketFeedSubscription
	}
	var tracked []selectedBook
	refresh := func() {
		for _, sub := range subscriptions {
			sub.Close()
		}
		subscriptions = nil
		tracked = nil
		for _, n := range []h.Network{h.Mainnet, h.Testnet} {
			s.mu.Lock()
			catalog := append([]market(nil), s.catalogues[n]...)
			s.mu.Unlock()
			if len(catalog) == 0 {
				readCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
				snapshot, e := a.clients[n].OutcomeMeta(readCtx)
				cancel()
				if e != nil {
					continue
				}
				catalog = catalogue(snapshot)
				s.mu.Lock()
				s.catalogues[n] = catalog
				s.mu.Unlock()
			}
			candidates := append([]market(nil), catalog...)
			sort.SliceStable(candidates, func(i, j int) bool {
				left, right := candidates[i], candidates[j]
				if (left.Status == "reported-settled") != (right.Status == "reported-settled") {
					return left.Status != "reported-settled"
				}
				li := left.Catalyst != nil && left.Catalyst.Time.After(s.now())
				rj := right.Catalyst != nil && right.Catalyst.Time.After(s.now())
				if li != rj {
					return li
				}
				if li && !left.Catalyst.Time.Equal(right.Catalyst.Time) {
					return left.Catalyst.Time.Before(right.Catalyst.Time)
				}
				return left.ID < right.ID
			})
			if len(candidates) > scannerUniverse {
				candidates = candidates[:scannerUniverse]
			}
			ids := []string{}
			for _, m := range candidates {
				ids = append(ids, m.ID)
			}
			s.mu.Lock()
			s.selected[n] = ids
			s.mu.Unlock()
			if a.fixture { // Existing historical captures only; never seeded synthetic history.
				for _, m := range catalog {
					if m.ID != "62958" {
						continue
					}
					enc, _ := h.EncodeOutcome(62958, 0)
					book, e := a.clients[n].OutcomeOrderBook(ctx, enc)
					if e == nil && book != nil {
						metrics, e := metricsFor(*book)
						if e == nil {
							p := intelligenceObservation{strconv.FormatUint(book.Time, 10), time.Time{}, metrics, bookData(*book)}
							s.mu.Lock()
							s.rows[rowKey(n, m.ID)] = intelligenceRow{Market: m, Network: n, Side: "0", Encoding: "629580", State: "historical fixture", Latest: &p, History: []intelligenceObservation{p}}
							s.mu.Unlock()
						}
					}
				}
				continue
			}
			if a.marketStream == nil || a.marketStream.stream == nil {
				continue
			}
			offset := int(s.now().Unix()/120) % 2 * scannerConcurrent
			for i := 0; i < scannerConcurrent && i < len(candidates); i++ {
				m := candidates[(offset+i)%len(candidates)]
				id, _ := strconv.ParseUint(m.ID, 10, 64)
				enc, e := h.EncodeOutcome(h.OutcomeID(id), 0)
				if e != nil {
					continue
				}
				sub, e := a.marketStream.stream.Subscribe(ctx, n, enc)
				if e == nil {
					subscriptions = append(subscriptions, sub)
					tracked = append(tracked, selectedBook{m, n, sub})
				}
			}
		}
	}
	refresh()
	ticks := time.NewTicker(5 * time.Second)
	defer ticks.Stop()
	rotate := time.NewTicker(120 * time.Second)
	defer rotate.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-rotate.C:
			refresh()
		case <-ticks.C:
			for _, t := range tracked {
				status, e := a.marketStream.stream.Status(t.n)
				if e != nil || !status.Connected {
					continue
				}
				o, ok := t.sub.Latest()
				if !ok || o.Generation != status.ConnectionGeneration {
					continue
				}
				if e = s.ingest(t.n, t.m, o, false); e == nil && a.history != nil {
					id, _ := strconv.ParseUint(t.m.ID, 10, 64)
					enc, _ := h.EncodeOutcome(h.OutcomeID(id), 0)
					if err := a.history.Record(t.n, enc, o); err != nil {
						s.mu.Lock()
						s.historyError = "Durable quote recording unavailable or at capacity; scanner memory and live books remain separate"
						s.mu.Unlock()
					}
				}
			}
		}
	}
}

// Only this documented three-role template establishes the named payout relation.
// Arbitrary questions, incomplete groups, other quotes and stale observations fail closed.
func (s *intelligenceService) relatedDiscrepancy(current intelligenceRow, now time.Time) ([]relatedSignalEvidence, string, bool) {
	switch current.Market.Name {
	case "template:policyRateIncrease", "template:policyRateDecrease", "template:policyRateNoChange":
	default:
		return nil, "", false
	}
	for _, q := range current.Market.Questions {
		if q.Name != "template:policyRateDecision" {
			continue
		}
		roles := map[string]intelligenceRow{}
		valid := true
		for _, stored := range s.rows {
			row := stored
			if row.Market.ID == current.Market.ID {
				row = current
			}
			if row.Network != current.Network {
				continue
			}
			linked := false
			for _, link := range row.Market.Questions {
				if link.ID == q.ID && link.Name == q.Name {
					linked = true
				}
			}
			if !linked {
				continue
			}
			switch row.Market.Name {
			case "template:policyRateIncrease", "template:policyRateDecrease", "template:policyRateNoChange":
				if _, exists := roles[row.Market.Name]; exists {
					valid = false
				}
				roles[row.Market.Name] = row
			}
		}
		// Current market may not have been present in s.rows on its first observation.
		if _, exists := s.rows[rowKey(current.Network, current.Market.ID)]; !exists {
			roles[current.Market.Name] = current
		}
		if !valid || len(roles) != 3 {
			continue
		}
		sum := new(big.Rat)
		anchor := current.Market.ID
		evidence := []relatedSignalEvidence{}
		for _, name := range []string{"template:policyRateIncrease", "template:policyRateDecrease", "template:policyRateNoChange"} {
			row, ok := roles[name]
			if !ok || row.Latest == nil || row.Latest.Metrics["midpoint"] == "" || row.Market.Status == "reported-settled" {
				valid = false
				break
			}
			if len(row.Market.Sides) != 2 || (row.Market.Sides[0] != "Yes" && row.Market.Sides[0] != "template:Yes") || (row.Market.Sides[1] != "No" && row.Market.Sides[1] != "template:No") {
				valid = false
				break
			}
			quote, ok := row.Market.Quote.Get()
			stamp, _ := strconv.ParseUint(row.Latest.Time, 10, 64)
			if !ok || quote != "USDC" || now.Sub(row.Latest.ReceivedAt) > 15*time.Second || stamp < uint64(now.Add(-15*time.Second).UnixMilli()) {
				valid = false
				break
			}
			covered := false
			for _, p := range row.History {
				dt := row.Latest.ReceivedAt.Sub(p.ReceivedAt)
				if dt >= 10*time.Second && dt <= 5*time.Minute {
					covered = true
					break
				}
			}
			if !covered {
				valid = false
				break
			}
			if row.Market.ID < anchor {
				anchor = row.Market.ID
			}
			sum.Add(sum, ix(row.Latest.Metrics["midpoint"]))
			evidence = append(evidence, relatedSignalEvidence{row.Market.ID, q.ID, *row.Latest})
		}
		if valid && anchor == current.Market.ID {
			deviation := new(big.Rat).Mul(new(big.Rat).Abs(new(big.Rat).Sub(sum, ix("1"))), ix("100"))
			if deviation.Cmp(ix(s.thresholds.RelatedDeviationPP)) >= 0 {
				return evidence, ival(sum), true
			}
		}
	}
	return nil, "", false
}
