// Package markethistory durably samples public quotes; it never records trades.
package markethistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

const MaxMarkets = 32
const MaxPoints = 2048
const MaxFileBytes = 1 << 20
const MaxBytes = 32 << 20
const Retention = 30 * 24 * time.Hour

var ErrCapacity = errors.New("recorded history capacity reached")

// Point preserves exact quote-derived values, with no invented trade volume.
type Point struct {
	Network    hip4.Network  `json:"network"`
	Encoding   string        `json:"encoding"`
	Coin       hip4.Coin     `json:"coin"`
	Time       string        `json:"time"`
	ReceivedAt time.Time     `json:"receivedAt"`
	BestBid    *hip4.Decimal `json:"bestBid,omitempty"`
	BestAsk    *hip4.Decimal `json:"bestAsk,omitempty"`
	Midpoint   *hip4.Decimal `json:"midpoint,omitempty"`
	Spread     *hip4.Decimal `json:"spread,omitempty"`
	BidDepth   hip4.Decimal  `json:"bidDepth"`
	AskDepth   hip4.Decimal  `json:"askDepth"`
	BookState  string        `json:"bookState"`
}
type series struct {
	Kind   string  `json:"kind"`
	Points []Point `json:"points"`
}

// Store has one process owner and bounded per-identity atomic JSON snapshots.
type Store struct {
	mu        sync.Mutex
	dir, kind string
	now       func() time.Time
	entries   map[string]series
	sizes     map[string]int
	lock      *os.File
	lastError string
}

func key(network hip4.Network, encoding hip4.OutcomeEncoding) (string, error) {
	if network != hip4.Mainnet && network != hip4.Testnet {
		return "", fmt.Errorf("invalid network")
	}
	if _, err := encoding.Coin(); err != nil {
		return "", err
	}
	return string(network) + "-" + strconv.FormatUint(uint64(encoding), 10), nil
}

// Open locks a private directory. A nil clock selects time.Now. Controlled data
// requires a distinct explicit kind and can never mix with recorded observations.
func Open(dir, kind string, clock func() time.Time) (*Store, error) {
	if kind != "kataret_recorded" && kind != "controlled_test" {
		return nil, fmt.Errorf("invalid history source")
	}
	if clock == nil {
		clock = time.Now
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("history directory already owned: %w", err)
	}
	s := &Store{dir: dir, kind: kind, now: clock, entries: map[string]series{}, sizes: map[string]int{}, lock: lock}
	fail := func(err error) (*Store, error) { s.Close(); return nil, err }
	files, err := os.ReadDir(dir)
	if err != nil {
		return fail(err)
	}
	total := 0
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".quote-") && !f.IsDir() {
			if err := os.Remove(filepath.Join(dir, f.Name())); err != nil {
				return fail(err)
			}
		}
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		if f.Type()&os.ModeSymlink != 0 || len(s.entries) >= MaxMarkets {
			return fail(ErrCapacity)
		}
		info, e := f.Info()
		if e != nil {
			return fail(e)
		}
		if info.Size() > MaxFileBytes || total+int(info.Size()) > MaxBytes {
			return fail(ErrCapacity)
		}
		raw, e := os.ReadFile(filepath.Join(dir, f.Name()))
		if e != nil {
			return fail(e)
		}
		var value series
		if e = json.Unmarshal(raw, &value); e != nil {
			return fail(e)
		}
		if value.Kind != kind || len(value.Points) > MaxPoints {
			return fail(fmt.Errorf("invalid stored history source or size"))
		}
		name := strings.TrimSuffix(f.Name(), ".json")
		var previous uint64
		for _, p := range value.Points {
			timestamp, e := validate(p)
			if e != nil || timestamp <= previous {
				return fail(fmt.Errorf("invalid persisted observation"))
			}
			previous = timestamp
			enc, _ := strconv.ParseUint(p.Encoding, 10, 64)
			k, _ := key(p.Network, hip4.OutcomeEncoding(enc))
			if k != name {
				return fail(fmt.Errorf("stored history identity mismatch"))
			}
		}
		s.entries[name] = value
		s.sizes[name] = len(raw)
		total += len(raw)
	}
	if err = s.prune(); err != nil {
		return fail(err)
	}
	return s, nil
}
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock != nil {
		syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
		s.lock.Close()
		s.lock = nil
	}
}
func validate(p Point) (uint64, error) {
	timestamp, err := strconv.ParseUint(p.Time, 10, 64)
	if err != nil || timestamp == 0 || timestamp > 1<<63-1 || strconv.FormatUint(timestamp, 10) != p.Time {
		return 0, fmt.Errorf("invalid source time")
	}
	encoding, err := strconv.ParseUint(p.Encoding, 10, 64)
	if err != nil || strconv.FormatUint(encoding, 10) != p.Encoding {
		return 0, fmt.Errorf("invalid encoding")
	}
	if _, err = key(p.Network, hip4.OutcomeEncoding(encoding)); err != nil {
		return 0, err
	}
	coin, _ := hip4.OutcomeEncoding(encoding).Coin()
	if p.Coin != coin || p.ReceivedAt.IsZero() {
		return 0, fmt.Errorf("invalid quote identity")
	}
	for _, d := range []*hip4.Decimal{p.BestBid, p.BestAsk, p.Midpoint, p.Spread, &p.BidDepth, &p.AskDepth} {
		if d != nil {
			if err := d.Validate(); err != nil {
				return 0, err
			}
		}
	}
	if p.BookState != "two-sided" && p.Midpoint != nil {
		return 0, fmt.Errorf("invalid midpoint provenance")
	}
	return timestamp, nil
}
func (s *Store) persist(k string, value series) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	total := len(raw)
	for name, size := range s.sizes {
		if name != k {
			total += size
		}
	}
	for len(raw) > MaxFileBytes && len(value.Points) > 1 {
		value.Points = value.Points[max(1, len(value.Points)/8):]
		raw, err = json.Marshal(value)
		if err != nil {
			return err
		}
		total = len(raw)
		for name, size := range s.sizes {
			if name != k {
				total += size
			}
		}
	}
	if len(raw) > MaxFileBytes || total > MaxBytes {
		return ErrCapacity
	}
	tmp, err := os.CreateTemp(s.dir, ".quote-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(name, filepath.Join(s.dir, k+".json")); err != nil {
		return err
	}
	directory, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	err = directory.Sync()
	directory.Close()
	if err != nil {
		return err
	}
	s.entries[k] = value
	s.sizes[k] = len(raw)
	return nil
}

// prune runs under exclusive ownership during startup and the store mutex on access.
func (s *Store) prune() error {
	cutoff := s.now().Add(-Retention).UnixMilli()
	for k, value := range s.entries {
		i := sort.Search(len(value.Points), func(i int) bool {
			timestamp, _ := strconv.ParseInt(value.Points[i].Time, 10, 64)
			return timestamp >= cutoff
		})
		if i == 0 {
			continue
		}
		if i == len(value.Points) {
			if err := os.Remove(filepath.Join(s.dir, k+".json")); err != nil && !os.IsNotExist(err) {
				return err
			}
			delete(s.entries, k)
			delete(s.sizes, k)
		} else {
			value.Points = append([]Point(nil), value.Points[i:]...)
			if err := s.persist(k, value); err != nil {
				return err
			}
		}
	}
	return nil
}

// Record samples at most once per five receipt seconds per interested book.
// Publication happens only after durable replacement succeeds.
func (s *Store) Record(network hip4.Network, encoding hip4.OutcomeEncoding, o hip4.MarketObservation) error {
	k, err := key(network, encoding)
	if err != nil {
		return err
	}
	coin, _ := encoding.Coin()
	now := s.now()
	source := time.UnixMilli(int64(o.Book.Time))
	if !o.Fresh || o.Book.Network != network || o.Book.Coin != coin || now.Sub(source) > 15*time.Second || source.Sub(now) > 2*time.Second || now.Sub(o.ReceivedAt) > 15*time.Second || o.ReceivedAt.Sub(now) > 2*time.Second {
		return fmt.Errorf("observation not fresh or mismatched")
	}
	book := o.Book
	p := Point{Network: network, Encoding: strconv.FormatUint(uint64(encoding), 10), Coin: coin, Time: strconv.FormatUint(book.Time, 10), ReceivedAt: o.ReceivedAt.UTC(), BookState: "two-sided", BidDepth: "0", AskDepth: "0"}
	if b, e := book.BestBid(); e == nil {
		p.BestBid = &b.Price
	}
	if a, e := book.BestAsk(); e == nil {
		p.BestAsk = &a.Price
	}
	if p.BestBid == nil && p.BestAsk == nil {
		p.BookState = "empty"
	} else if p.BestBid == nil || p.BestAsk == nil {
		p.BookState = "one-sided"
	} else {
		spread, e := book.AbsoluteSpread()
		if e != nil {
			return e
		}
		p.Spread = &spread
		if cmp, _ := spread.Cmp("0"); cmp < 0 {
			p.BookState = "crossed"
		} else {
			mid, e := book.Midpoint()
			if e != nil {
				return e
			}
			p.Midpoint = &mid
		}
	}
	if d, e := book.Depth(hip4.BookBid); e == nil {
		p.BidDepth = d.Quantity
	}
	if d, e := book.Depth(hip4.BookAsk); e == nil {
		p.AskDepth = d.Quantity
	}
	timestamp, err := validate(p)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock == nil {
		return fmt.Errorf("history store closed")
	}
	if err = s.prune(); err != nil {
		return err
	}
	value := s.entries[k]
	value.Kind = s.kind
	if len(value.Points) > 0 {
		last := value.Points[len(value.Points)-1]
		previous, _ := strconv.ParseUint(last.Time, 10, 64)
		if timestamp < previous {
			return fmt.Errorf("out of order")
		}
		if timestamp == previous {
			p.ReceivedAt = last.ReceivedAt
			if reflect.DeepEqual(p, last) {
				return nil
			}
			return fmt.Errorf("conflicting source timestamp")
		}
		if p.ReceivedAt.Sub(last.ReceivedAt) < 5*time.Second {
			return nil
		}
	} else if len(s.entries) >= MaxMarkets {
		return ErrCapacity
	}
	value.Points = append(append([]Point(nil), value.Points...), p)
	if len(value.Points) > MaxPoints {
		value.Points = value.Points[len(value.Points)-MaxPoints:]
	}
	if err = s.persist(k, value); err != nil {
		s.lastError = "History recording temporarily unavailable"
		return err
	}
	s.lastError = ""
	return nil
}

// Query returns defensive, chronological sampled observations. Empty buckets are
// omitted; consumers must show gaps, never fill them with zero or interpolation.
func (s *Store) Query(network hip4.Network, encoding hip4.OutcomeEncoding, start, end int64, interval int64) ([]Point, string, string, error) {
	k, err := key(network, encoding)
	if err != nil {
		return nil, "", "", err
	}
	if start < 0 || end < start || end-start > Retention.Milliseconds() || interval < 5000 || interval > 86400000 {
		return nil, "", "", fmt.Errorf("invalid history window")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock == nil {
		return nil, "", "", fmt.Errorf("history store closed")
	}
	if err = s.prune(); err != nil {
		return nil, "", "", err
	}
	out := []Point{}
	var bucket int64 = -1
	for _, point := range s.entries[k].Points {
		timestamp, _ := strconv.ParseInt(point.Time, 10, 64)
		if timestamp < start || timestamp > end {
			continue
		}
		b := timestamp / interval
		if b == bucket {
			out[len(out)-1] = point
		} else {
			out = append(out, point)
			bucket = b
		}
	}
	raw, _ := json.Marshal(out)
	var defensive []Point
	json.Unmarshal(raw, &defensive)
	return defensive, s.kind, s.lastError, nil
}
