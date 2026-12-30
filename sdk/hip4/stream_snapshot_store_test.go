package hip4

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func testStreamSnapshotBook(
	network Network,
	coin Coin,
	timestamp uint64,
) OrderBook {
	return OrderBook{
		Network: network,
		Coin:    coin,
		Time:    timestamp,
		Levels: [2][]BookLevel{
			{},
			{
				{
					Price:      "0.47",
					Quantity:   "82.0",
					OrderCount: 1,
				},
			},
		},
	}
}

func TestStreamSnapshotStoreLifecycle(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10,
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	store.now = func() time.Time {
		return time.UnixMilli(1000)
	}

	generation, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	book := testStreamSnapshotBook(
		Testnet,
		"#110741",
		100,
	)

	updated, err := store.put(
		key,
		generation,
		book,
	)

	if err != nil || !updated {
		t.Fatalf("initial snapshot failed: %v", err)
	}

	first, exists, fresh := store.get(key)

	if !exists || !fresh {
		t.Fatal("expected fresh snapshot")
	}

	updated, err = store.put(
		key,
		generation,
		book,
	)

	if err != nil || updated {
		t.Fatal("duplicate snapshot accepted")
	}

	second, _, _ := store.get(key)

	if !second.ReceivedAt.Equal(first.ReceivedAt) {
		t.Fatal("duplicate refreshed observation time")
	}

	book.Time = 99

	_, err = store.put(key, generation, book)

	if !errors.Is(err, ErrSnapshotOutOfOrder) {
		t.Fatalf("expected out-of-order error: %v", err)
	}

	store.endSession(Testnet, generation)

	_, exists, fresh = store.get(key)

	if !exists || fresh {
		t.Fatal("disconnected snapshot marked fresh")
	}

	nextGeneration, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	if nextGeneration <= generation {
		t.Fatal("generation did not advance")
	}

	_, _, fresh = store.get(key)

	if fresh {
		t.Fatal("reconnection refreshed old snapshot")
	}

	book.Time = 101

	_, err = store.put(key, generation, book)

	if !errors.Is(err, ErrSnapshotInactiveSession) {
		t.Fatal("obsolete generation accepted")
	}

	updated, err = store.put(
		key,
		nextGeneration,
		book,
	)

	if err != nil || !updated {
		t.Fatalf("new generation rejected: %v", err)
	}

	store.endSession(Testnet, generation)

	_, _, fresh = store.get(key)

	if !fresh {
		t.Fatal("obsolete disconnect invalidated new session")
	}
}

func TestStreamSnapshotStoreDefensiveCopy(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10,
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	store.now = func() time.Time {
		return time.UnixMilli(1000)
	}

	generation, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	book := testStreamSnapshotBook(
		Testnet,
		"#110741",
		100,
	)

	_, err = store.put(key, generation, book)
	if err != nil {
		t.Fatal(err)
	}

	book.Levels[1][0].Price = "0.99"

	first, _, _ := store.get(key)

	if first.Book.Asks()[0].Price != "0.47" {
		t.Fatal("caller mutated stored snapshot")
	}

	first.Book.Levels[1][0].Price = "0.01"

	second, _, _ := store.get(key)

	if second.Book.Asks()[0].Price != "0.47" {
		t.Fatal("reader mutated stored snapshot")
	}

	if second.Book.Levels[0] == nil {
		t.Fatal("empty bid array became null")
	}
}

func TestStreamSnapshotStoreCapacity(t *testing.T) {
	store, err := newStreamSnapshotStore(
		1,
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	store.now = func() time.Time {
		return time.UnixMilli(1000)
	}

	generation, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	first := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	second := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110740,
	}

	_, err = store.put(
		first,
		generation,
		testStreamSnapshotBook(
			Testnet, "#110741", 100,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.put(
		second,
		generation,
		testStreamSnapshotBook(
			Testnet, "#110740", 100,
		),
	)

	if !errors.Is(err, ErrSnapshotCapacity) {
		t.Fatal("capacity limit not enforced")
	}

	store.remove(first)

	_, err = store.put(
		second,
		generation,
		testStreamSnapshotBook(
			Testnet, "#110740", 101,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	if store.size() != 1 {
		t.Fatal("incorrect store size")
	}
}

func TestStreamSnapshotStoreNetworkIsolation(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10,
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, network := range []Network{
		Mainnet,
		Testnet,
	} {
		store.now = func() time.Time {
			return time.UnixMilli(1000)
		}

		generation, err := store.beginSession(network)
		if err != nil {
			t.Fatal(err)
		}

		key := streamSubscriptionKey{
			Network:  network,
			Encoding: 110741,
		}

		book := testStreamSnapshotBook(
			network,
			"#110741",
			100,
		)

		_, err = store.put(key, generation, book)
		if err != nil {
			t.Fatal(err)
		}
	}

	store.endSession(Testnet, 1)

	_, _, mainnetFresh := store.get(
		streamSubscriptionKey{
			Network:  Mainnet,
			Encoding: 110741,
		},
	)

	_, _, testnetFresh := store.get(
		streamSubscriptionKey{
			Network:  Testnet,
			Encoding: 110741,
		},
	)

	if !mainnetFresh || testnetFresh {
		t.Fatal("network isolation failed")
	}
}

func TestStreamSnapshotStoreConcurrentAccess(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10,
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	store.now = func() time.Time {
		return time.UnixMilli(1000)
	}

	generation, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	var workers sync.WaitGroup

	for i := 0; i < 8; i++ {
		workers.Add(1)

		go func() {
			defer workers.Done()

			for j := 0; j < 100; j++ {
				snapshot, exists, _ := store.get(key)

				if exists {
					snapshot.Book.Levels[1][0].Price =
						"0.99"
				}
			}
		}()
	}

	for timestamp := uint64(1); timestamp <= 100; timestamp++ {
		_, err := store.put(
			key,
			generation,
			testStreamSnapshotBook(
				Testnet,
				"#110741",
				timestamp,
			),
		)

		if err != nil {
			t.Error(err)
			break
		}
	}

	workers.Wait()

	snapshot, exists, fresh := store.get(key)

	if !exists || !fresh {
		t.Fatal("expected fresh final snapshot")
	}

	if snapshot.Book.Time != 100 {
		t.Fatal("incorrect final timestamp")
	}

	if snapshot.Book.Asks()[0].Price != "0.47" {
		t.Fatal("concurrent reader mutated snapshot")
	}
}

func TestStreamSnapshotStoreFreshness(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10,
		15*time.Second,
	)
	if err != nil {
		t.Fatal(err)
	}

	store.now = func() time.Time {
		return time.UnixMilli(1000)
	}

	generation, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	_, err = store.put(
		key,
		generation,
		testStreamSnapshotBook(
			Testnet, "#110741", 100,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate an old observation without sleeping.
	store.mu.Lock()

	snapshot := store.entries[key]
	snapshot.ReceivedAt = store.now().Add(
		-16 * time.Second,
	)
	store.entries[key] = snapshot

	store.mu.Unlock()

	_, exists, fresh := store.get(key)

	if !exists || fresh {
		t.Fatal("expired snapshot marked fresh")
	}
}
