package hip4

import (
	"errors"
	"testing"
	"time"
)

func TestStreamSnapshotFreshnessEnforcement(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10, 15*time.Second,
	)
	if err != nil {
		t.Fatal(err)
	}

	now := time.UnixMilli(1797514930932)

	store.now = func() time.Time {
		return now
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
		uint64(now.UnixMilli()),
	)

	expired := cloneStreamOrderBook(book)
	expired.Time = uint64(
		now.Add(-16 * time.Second).UnixMilli(),
	)

	_, err = store.put(key, generation, expired)

	if !errors.Is(err, ErrSnapshotExpired) {
		t.Fatalf("expected expired snapshot: %v", err)
	}

	future := cloneStreamOrderBook(book)
	future.Time = uint64(
		now.Add(3 * time.Second).UnixMilli(),
	)

	_, err = store.put(key, generation, future)

	if !errors.Is(err, ErrSnapshotFutureTimestamp) {
		t.Fatalf("expected future timestamp rejection: %v", err)
	}

	if store.size() != 0 || store.bytesUsed() != 0 {
		t.Fatal("invalid snapshot mutated store")
	}

	updated, err := store.put(
		key, generation, book,
	)

	if err != nil || !updated {
		t.Fatalf("valid snapshot rejected: %v", err)
	}

	original, _, fresh := store.get(key)

	if !fresh {
		t.Fatal("valid snapshot marked stale")
	}

	conflict := cloneStreamOrderBook(book)
	conflict.Levels[1][0].Price = "0.99"

	_, err = store.put(
		key, generation, conflict,
	)

	if !errors.Is(err, ErrSnapshotTimestampConflict) {
		t.Fatalf("expected timestamp conflict: %v", err)
	}

	current, _, _ := store.get(key)

	if current.Book.Asks()[0].Price != "0.47" {
		t.Fatal("conflict replaced accepted price")
	}

	if !current.ReceivedAt.Equal(original.ReceivedAt) {
		t.Fatal("conflict refreshed receipt time")
	}

	// Advance the clock without sleeping.
	now = now.Add(15 * time.Second)

	_, exists, fresh := store.get(key)

	if !exists || fresh {
		t.Fatal("expired snapshot marked fresh")
	}
}

func TestStreamSnapshotReplayAcrossGenerations(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10, time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	now := time.UnixMilli(1797514930932)

	store.now = func() time.Time {
		return now
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	first, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	book := testStreamSnapshotBook(
		Testnet,
		"#110741",
		uint64(now.UnixMilli()),
	)

	_, err = store.put(key, first, book)
	if err != nil {
		t.Fatal(err)
	}

	original, _, _ := store.get(key)

	store.endSession(Testnet, first)

	second, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(time.Second)

	updated, err := store.put(key, second, book)

	if err != nil || updated {
		t.Fatal("replayed observation was accepted")
	}

	current, exists, fresh := store.get(key)

	if !exists || fresh {
		t.Fatal("replayed snapshot marked fresh")
	}

	if current.Generation != first {
		t.Fatal("replay changed connection generation")
	}

	if !current.ReceivedAt.Equal(original.ReceivedAt) {
		t.Fatal("replay refreshed receipt time")
	}

	conflict := cloneStreamOrderBook(book)
	conflict.Levels[1][0].Quantity = "100"

	_, err = store.put(key, second, conflict)

	if !errors.Is(err, ErrSnapshotTimestampConflict) {
		t.Fatalf("cross-generation conflict accepted: %v", err)
	}

	book.Time = uint64(now.UnixMilli())

	updated, err = store.put(key, second, book)

	if err != nil || !updated {
		t.Fatalf("new observation rejected: %v", err)
	}

	current, exists, fresh = store.get(key)

	if !exists || !fresh || current.Generation != second {
		t.Fatal("new generation snapshot not fresh")
	}
}
