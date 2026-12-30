package hip4

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestStreamSnapshotMemoryAccounting(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10, time.Minute,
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
		Testnet, "#110741", 100,
	)

	data, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.put(key, generation, book)
	if err != nil {
		t.Fatal(err)
	}

	if store.bytesUsed() != len(data) {
		t.Fatal("incorrect initial memory accounting")
	}

	_, err = store.put(key, generation, book)
	if err != nil {
		t.Fatal(err)
	}

	if store.bytesUsed() != len(data) {
		t.Fatal("duplicate changed memory accounting")
	}

	book.Time = 101
	book.Levels[1][0].Quantity = "123456789.12345"

	data, err = json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.put(key, generation, book)
	if err != nil {
		t.Fatal(err)
	}

	if store.bytesUsed() != len(data) {
		t.Fatal("replacement double-counted memory")
	}

	store.remove(key)
	store.remove(key)

	if store.bytesUsed() != 0 || store.size() != 0 {
		t.Fatal("removal leaked memory accounting")
	}
}

func TestStreamSnapshotMemoryEviction(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10, time.Minute,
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
		Encoding: 110740,
	}

	second := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	third := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110750,
	}

	firstBook := testStreamSnapshotBook(
		Testnet, "#110740", 100,
	)

	secondBook := testStreamSnapshotBook(
		Testnet, "#110741", 100,
	)

	thirdBook := testStreamSnapshotBook(
		Testnet, "#110750", 100,
	)

	data, err := json.Marshal(firstBook)
	if err != nil {
		t.Fatal(err)
	}

	// Allow exactly two equally sized snapshots.
	store.maxBytes = len(data) * 2

	_, err = store.put(
		first, generation, firstBook,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.put(
		second, generation, secondBook,
	)
	if err != nil {
		t.Fatal(err)
	}

	// Establish deterministic eviction ordering.
	store.mu.Lock()

	snapshot := store.entries[first]
	snapshot.ReceivedAt = store.now().Add(
		-time.Second,
	)
	store.entries[first] = snapshot

	store.mu.Unlock()

	_, err = store.put(
		third, generation, thirdBook,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, exists, _ := store.get(first); exists {
		t.Fatal("oldest snapshot was not evicted")
	}

	if _, exists, _ := store.get(second); !exists {
		t.Fatal("newer snapshot incorrectly evicted")
	}

	if _, exists, _ := store.get(third); !exists {
		t.Fatal("incoming snapshot missing")
	}

	if store.size() != 2 {
		t.Fatal("incorrect entry count")
	}

	if store.bytesUsed() > store.maxBytes {
		t.Fatal("aggregate memory budget exceeded")
	}
}

func TestStreamSnapshotMemoryOversized(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10, time.Minute,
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

	store.maxBytes = 1

	_, err = store.put(
		key,
		generation,
		testStreamSnapshotBook(
			Testnet, "#110741", 100,
		),
	)

	if !errors.Is(err, ErrSnapshotSize) {
		t.Fatalf("expected size rejection: %v", err)
	}

	if store.size() != 0 || store.bytesUsed() != 0 {
		t.Fatal("rejected snapshot mutated store")
	}
}
