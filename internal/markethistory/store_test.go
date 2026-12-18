package markethistory

import (
	"errors"
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func quote(now time.Time, enc hip4.OutcomeEncoding) hip4.MarketObservation {
	coin, _ := enc.Coin()
	return hip4.MarketObservation{Fresh: true, ReceivedAt: now, Book: hip4.OrderBook{Network: hip4.Testnet, Coin: coin, Time: uint64(now.UnixMilli()), Levels: [2][]hip4.BookLevel{{{Price: "0.400000000000000001", Quantity: "9007199254740993", OrderCount: 1}}, {{Price: "0.6", Quantity: "2", OrderCount: 1}}}}}
}
func TestDurabilityIdentityAndCopies(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	s, e := Open(dir, "kataret_recorded", func() time.Time { return now })
	if e != nil {
		t.Fatal(e)
	}
	if _, err := Open(dir, "kataret_recorded", nil); err == nil {
		t.Fatal("concurrent owner accepted")
	}
	o := quote(now, 110740)
	if e = s.Record(hip4.Testnet, 110740, o); e != nil {
		t.Fatal(e)
	}
	p, _, _, e := s.Query(hip4.Testnet, 110740, now.Add(-time.Minute).UnixMilli(), now.UnixMilli(), 5000)
	if e != nil || len(p) != 1 || p[0].BestBid.String() != "0.400000000000000001" || p[0].BidDepth != "9007199254740993" {
		t.Fatalf("exact history lost %+v %v", p, e)
	}
	*p[0].BestBid = "0.1"
	again, _, _, _ := s.Query(hip4.Testnet, 110740, now.Add(-time.Minute).UnixMilli(), now.UnixMilli(), 5000)
	if *again[0].BestBid == "0.1" {
		t.Fatal("query alias")
	}
	other, _, _, _ := s.Query(hip4.Mainnet, 110740, now.Add(-time.Minute).UnixMilli(), now.UnixMilli(), 5000)
	if len(other) != 0 {
		t.Fatal("network contamination")
	}
	s.Close()
	s, e = Open(dir, "kataret_recorded", func() time.Time { return now })
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	again, _, _, _ = s.Query(hip4.Testnet, 110740, now.Add(-time.Minute).UnixMilli(), now.UnixMilli(), 5000)
	if len(again) != 1 {
		t.Fatal("restart lost history")
	}
}
func TestSamplingInvalidationAndBookShapes(t *testing.T) {
	now := time.Now()
	s, _ := Open(t.TempDir(), "kataret_recorded", func() time.Time { return now })
	defer s.Close()
	o := quote(now, 110740)
	if e := s.Record(hip4.Testnet, 110740, o); e != nil {
		t.Fatal(e)
	}
	if e := s.Record(hip4.Testnet, 110740, o); e != nil {
		t.Fatal("replay rejected", e)
	}
	conflict := o
	conflict.Book.Levels[0] = []hip4.BookLevel{{Price: "0.2", Quantity: "1"}}
	if s.Record(hip4.Testnet, 110740, conflict) == nil {
		t.Fatal("timestamp conflict accepted")
	}
	now = now.Add(time.Second)
	if s.Record(hip4.Testnet, 110740, quote(now, 110740)) != nil {
		t.Fatal("sampling failed")
	}
	if len(s.entries["testnet-110740"].Points) != 1 {
		t.Fatal("oversampled")
	}
	now = now.Add(5 * time.Second)
	one := quote(now, 110740)
	one.Book.Levels[1] = nil
	s.Record(hip4.Testnet, 110740, one)
	now = now.Add(5 * time.Second)
	cross := quote(now, 110740)
	cross.Book.Levels[0][0].Price = "0.8"
	s.Record(hip4.Testnet, 110740, cross)
	for _, p := range s.entries["testnet-110740"].Points[1:] {
		if p.Midpoint != nil {
			t.Fatal("invented midpoint")
		}
	}
	stale := quote(now.Add(-time.Minute), 110740)
	if s.Record(hip4.Testnet, 110740, stale) == nil {
		t.Fatal("stale accepted")
	}
	future := quote(now.Add(time.Hour), 110740)
	if s.Record(hip4.Testnet, 110740, future) == nil {
		t.Fatal("future accepted")
	}
	bad := quote(now, 110741)
	if s.Record(hip4.Testnet, 110740, bad) == nil {
		t.Fatal("wrong coin accepted")
	}
	now = now.Add(Retention + time.Hour)
	points, _, _, e := s.Query(hip4.Testnet, 110740, now.Add(-Retention).UnixMilli(), now.UnixMilli(), 5000)
	if e != nil || len(points) != 0 || len(s.entries) != 0 {
		t.Fatal("retention failed")
	}
}
func TestHistoryBoundsAndRecovery(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	s, _ := Open(dir, "kataret_recorded", func() time.Time { return now })
	for i := 0; i < MaxMarkets; i++ {
		enc := hip4.OutcomeEncoding(1000 + i*10)
		if e := s.Record(hip4.Testnet, enc, quote(now, enc)); e != nil {
			t.Fatal(e)
		}
	}
	if e := s.Record(hip4.Testnet, 9990, quote(now, 9990)); !errors.Is(e, ErrCapacity) {
		t.Fatal("unbounded identities", e)
	}
	if _, _, _, e := s.Query(hip4.Testnet, 1000, 0, now.UnixMilli(), 5000); e == nil {
		t.Fatal("unbounded query")
	}
	s.Close()
	os.WriteFile(filepath.Join(dir, "testnet-1000.json"), []byte(`{"kind":"kataret_recorded","points":[{"time":"broken"}]}`), 0600)
	if _, e := Open(dir, "kataret_recorded", nil); e == nil {
		t.Fatal("corrupt history accepted")
	}
}
func TestHistoryConcurrentCollection(t *testing.T) {
	now := time.Now()
	s, _ := Open(t.TempDir(), "kataret_recorded", func() time.Time { return now })
	defer s.Close()
	done := make(chan struct{}, 20)
	for i := 0; i < 20; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			s.Record(hip4.Testnet, 110740, quote(now, 110740))
			s.Query(hip4.Testnet, 110740, now.Add(-time.Hour).UnixMilli(), now.UnixMilli(), 5000)
		}()
	}
	for i := 0; i < 20; i++ {
		<-done
	}
	if len(s.entries["testnet-110740"].Points) != 1 {
		t.Fatal("duplicate concurrent sample")
	}
}

func TestClosedStoreCannotWriteAfterOwnershipTransfers(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	original, err := Open(dir, "kataret_recorded", nil)
	if err != nil {
		t.Fatal(err)
	}
	original.Close()
	original.Close()
	replacement, err := Open(dir, "kataret_recorded", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if err := original.Record(hip4.Testnet, 110740, quote(now, 110740)); err == nil {
		t.Fatal("closed owner wrote after ownership transferred")
	}
	if _, _, _, err := original.Query(hip4.Testnet, 110740, now.Add(-time.Minute).UnixMilli(), now.UnixMilli(), 5000); err == nil {
		t.Fatal("closed owner queried mutable persistence")
	}
	if err := replacement.Record(hip4.Testnet, 110740, quote(now, 110740)); err != nil {
		t.Fatal(err)
	}
}
