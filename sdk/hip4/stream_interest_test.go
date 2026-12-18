package hip4

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestStreamInterestLifecycleFencesPublication(t *testing.T) {
	s, err := NewMarketStream(MarketStreamConfig{SnapshotCapacity: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.store.now = func() time.Time { return time.UnixMilli(1000) }
	key := streamSubscriptionKey{Testnet, 110741}
	ctx := context.Background()
	first, err := s.Subscribe(ctx, Testnet, key.Encoding)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := s.Subscribe(ctx, Testnet, key.Encoding)
	if err != nil {
		t.Fatal(err)
	}
	if first.generation == 0 || first.generation != shared.generation {
		t.Fatal("shared interest changed generation")
	}
	conn, err := s.store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}
	book := testStreamSnapshotBook(Testnet, "#110741", 1000)
	if _, err = s.registry.publish(key, first.generation, conn, book); err != nil {
		t.Fatal(err)
	}
	first.Close()
	if _, ok := shared.Latest(); !ok {
		t.Fatal("nonfinal release removed snapshot")
	}
	old := shared.generation
	shared.Close()
	if _, ok, _ := s.store.get(key); ok || s.store.totalBytes != 0 {
		t.Fatal("final release retained snapshot bytes")
	}
	next, err := s.Subscribe(ctx, Testnet, key.Encoding)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if next.generation <= old {
		t.Fatal("generation reused")
	}
	if _, err = s.registry.publish(key, old, conn, book); !errors.Is(err, ErrStreamInterestChanged) {
		t.Fatalf("obsolete publication accepted: %v", err)
	}
	if _, ok := next.Latest(); ok {
		t.Fatal("old snapshot leaked across interest lifecycle")
	}
	if _, err = s.registry.publish(key, next.generation, conn, book); err != nil {
		t.Fatal(err)
	}
	observation, ok := next.Latest()
	if !ok {
		t.Fatal("new publication absent")
	}
	observation.Book.Levels[1][0].Price = "0.99"
	again, _ := next.Latest()
	if again.Book.Asks()[0].Price != "0.47" {
		t.Fatal("observation alias")
	}
}

func TestStreamInterestGenerationExhaustion(t *testing.T) {
	admission, _ := newStreamAdmission()
	r, _ := newStreamRegistry(admission)
	r.generation = ^uint64(0) - 1
	key := streamSubscriptionKey{Testnet, 110741}
	release, err := r.acquire(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := r.acquire(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	shared()
	release()
	if _, err = r.acquire(context.Background(), key); !errors.Is(err, ErrStreamInterestGenerationExhausted) {
		t.Fatalf("generation wrapped: %v", err)
	}
	if len(r.entries) != 0 {
		t.Fatal("retained historical registry entries")
	}
}

func TestStreamInterestReleasePublicationRace(t *testing.T) {
	s, _ := NewMarketStream(MarketStreamConfig{SnapshotCapacity: 1})
	defer s.Close()
	s.store.now = func() time.Time { return time.UnixMilli(1000) }
	conn, _ := s.store.beginSession(Testnet)
	key := streamSubscriptionKey{Testnet, 110741}
	book := testStreamSnapshotBook(Testnet, "#110741", 1000)
	for i := 0; i < 200; i++ {
		sub, err := s.Subscribe(context.Background(), Testnet, key.Encoding)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); s.registry.publish(key, sub.generation, conn, book) }()
		go func() { defer wg.Done(); sub.Close() }()
		wg.Wait()
		if _, exists, _ := s.store.get(key); exists {
			t.Fatal("final release raced stale snapshot into store")
		}
		if s.store.totalBytes != 0 {
			t.Fatal("release leaked bytes")
		}
	}
}

func TestStreamInterestReconcileEpochs(t *testing.T) {
	for _, phase := range []streamSubscriptionPhase{streamSubscribePending, streamSubscriptionActive, streamUnsubscribePending} {
		t.Run(fmt.Sprint(phase), func(t *testing.T) {
			admission, _ := newStreamAdmission()
			state, _ := newStreamSubscriptionState(admission)
			defer state.releaseAfterConnectionClosed()
			state.entries["#110741"] = &streamPhysicalSubscription{encoding: 110741, interestGeneration: 1, phase: phase, release: func() {}}
			if _, _, err := state.nextInterestOperation([]streamInterest{{110741, 2}}); !errors.Is(err, ErrStreamInterestChanged) {
				t.Fatalf("old physical epoch reused: %v", err)
			}
		})
	}
}

func TestStreamInterestCapacityReclaimedAcrossMarkets(t *testing.T) {
	s, _ := NewMarketStream(MarketStreamConfig{SnapshotCapacity: 1})
	defer s.Close()
	s.store.now = func() time.Time { return time.UnixMilli(1000) }
	connection, _ := s.store.beginSession(Testnet)
	for i := 0; i < 500; i++ {
		encoding := OutcomeEncoding(110740 + i*10)
		sub, err := s.Subscribe(context.Background(), Testnet, encoding)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Subscribe(context.Background(), Testnet, encoding+1); !errors.Is(err, ErrStreamDesiredCapacity) {
			t.Fatalf("interest exceeded storage capacity: %v", err)
		}
		coin, _ := encoding.Coin()
		book := testStreamSnapshotBook(Testnet, coin, 1000)
		if _, err = s.registry.publish(streamSubscriptionKey{Testnet, encoding}, sub.generation, connection, book); err != nil {
			t.Fatal(err)
		}
		sub.Close()
		if len(s.registry.entries) != 0 || len(s.store.entries) != 0 || s.store.totalBytes != 0 {
			t.Fatal("retained market history")
		}
	}
}

func TestStreamInterestRecyclePreservesFailureBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		policy := defaultStreamRetryPolicy()
		stop := errors.New("verified lifecycle recycles")
		attempts := 0
		started := time.Now()
		err := runStreamWithRetry(context.Background(), policy, func(context.Context) error {
			attempts++
			if attempts <= 10 {
				return ErrStreamInterestChanged
			}
			return stop
		})
		if !errors.Is(err, stop) || attempts != 11 || time.Since(started) != 60*time.Second {
			t.Fatalf("healthy churn consumed failure allowance or bypassed pacing: %v attempts=%d elapsed=%s", err, attempts, time.Since(started))
		}
	})
}

func TestStreamInterestRetiredHistoryBound(t *testing.T) {
	admission, _ := newStreamAdmission()
	state, _ := newStreamSubscriptionState(admission)
	for i := 0; i < defaultStreamMaxDesiredSubscriptions; i++ {
		encoding := OutcomeEncoding(110740 + i*10)
		coin, _ := encoding.Coin()
		state.retired[coin] = encoding
	}
	released := false
	state.entries["#220740"] = &streamPhysicalSubscription{encoding: 220740, phase: streamUnsubscribePending, deadline: time.Now().Add(time.Minute), release: func() { released = true }}
	ack := streamAcknowledgement{Method: streamMethodUnsubscribe, Subscription: streamSubscription{Type: streamChannelL2Book, Coin: "#220740"}}
	if err := state.acknowledge(ack, time.Now()); !errors.Is(err, ErrStreamInterestChanged) {
		t.Fatalf("retired history bound not enforced: %v", err)
	}
	if !released || len(state.retired) != defaultStreamMaxDesiredSubscriptions || len(state.entries) != 0 {
		t.Fatal("history overflow or physical permit leak")
	}
}
