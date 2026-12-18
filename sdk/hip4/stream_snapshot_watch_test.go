package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestStreamSnapshotWatchLifecycle(t *testing.T) {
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

	channel, release, err := store.watch(
		context.Background(), key,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	requireNoSnapshotSignal(t, channel)

	book := testStreamSnapshotBook(
		Testnet, "#110741", 100,
	)

	_, err = store.put(key, generation, book)
	if err != nil {
		t.Fatal(err)
	}

	requireSnapshotSignal(t, channel)

	snapshot, exists, fresh := store.get(key)

	if !exists || !fresh {
		t.Fatal("notification without fresh snapshot")
	}

	if snapshot.Book.Time != 100 {
		t.Fatal("incorrect notified snapshot")
	}

	// Identical observations must not notify.
	_, err = store.put(key, generation, book)
	if err != nil {
		t.Fatal(err)
	}

	requireNoSnapshotSignal(t, channel)

	// Rejected observations must not notify.
	conflict := cloneStreamOrderBook(book)
	conflict.Levels[1][0].Price = "0.99"

	_, err = store.put(key, generation, conflict)

	if !errors.Is(err, ErrSnapshotTimestampConflict) {
		t.Fatalf("expected timestamp conflict: %v", err)
	}

	requireNoSnapshotSignal(t, channel)

	// A newer observation must notify.
	book.Time = 101

	_, err = store.put(key, generation, book)
	if err != nil {
		t.Fatal(err)
	}

	requireSnapshotSignal(t, channel)

	// Disconnection must notify consumers.
	store.endSession(Testnet, generation)

	requireSnapshotSignal(t, channel)

	_, exists, fresh = store.get(key)

	if !exists || fresh {
		t.Fatal("disconnect did not invalidate snapshot")
	}

	// Repeated disconnection must not notify.
	store.endSession(Testnet, generation)

	requireNoSnapshotSignal(t, channel)

	// Removing the observation must notify.
	store.remove(key)

	requireSnapshotSignal(t, channel)

	if _, exists, _ := store.get(key); exists {
		t.Fatal("removed snapshot still available")
	}

	store.remove(key)

	requireNoSnapshotSignal(t, channel)
}

func TestStreamSnapshotWatchEviction(t *testing.T) {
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

	firstBook := testStreamSnapshotBook(
		Testnet, "#110740", 100,
	)

	secondBook := testStreamSnapshotBook(
		Testnet, "#110741", 100,
	)

	data, err := json.Marshal(firstBook)
	if err != nil {
		t.Fatal(err)
	}

	// Allow only one snapshot.
	store.maxBytes = len(data)

	ctx := context.Background()

	a, releaseA, err := store.watch(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseA()

	b, releaseB, err := store.watch(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseB()

	_, err = store.put(
		first, generation, firstBook,
	)
	if err != nil {
		t.Fatal(err)
	}

	requireSnapshotSignal(t, a)
	requireNoSnapshotSignal(t, b)

	_, err = store.put(
		second, generation, secondBook,
	)
	if err != nil {
		t.Fatal(err)
	}

	// First watcher learns its snapshot was evicted.
	requireSnapshotSignal(t, a)

	// Second watcher learns its snapshot arrived.
	requireSnapshotSignal(t, b)

	if _, exists, _ := store.get(first); exists {
		t.Fatal("evicted snapshot remains available")
	}

	if _, exists, fresh := store.get(second); !exists || !fresh {
		t.Fatal("replacement snapshot unavailable")
	}

	if store.notifier.size() != 2 {
		t.Fatal("eviction removed consumer interest")
	}
}

func TestStreamSnapshotWatchNetworkIsolation(t *testing.T) {
	store, err := newStreamSnapshotStore(
		10, time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	store.now = func() time.Time {
		return time.UnixMilli(1000)
	}

	ctx := context.Background()

	mainKey := streamSubscriptionKey{
		Network:  Mainnet,
		Encoding: 110741,
	}

	testKey := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	mainChannel, releaseMain, err :=
		store.watch(ctx, mainKey)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseMain()

	testChannel, releaseTest, err :=
		store.watch(ctx, testKey)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseTest()

	generation, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.put(
		testKey,
		generation,
		testStreamSnapshotBook(
			Testnet, "#110741", 100,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	requireSnapshotSignal(t, testChannel)
	requireNoSnapshotSignal(t, mainChannel)

	store.endSession(Testnet, generation)

	requireSnapshotSignal(t, testChannel)
	requireNoSnapshotSignal(t, mainChannel)

	next, err := store.beginSession(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	if next <= generation {
		t.Fatal("generation did not advance")
	}

	// An obsolete disconnect must not notify.
	store.endSession(Testnet, generation)

	requireNoSnapshotSignal(t, testChannel)
	requireNoSnapshotSignal(t, mainChannel)
}
