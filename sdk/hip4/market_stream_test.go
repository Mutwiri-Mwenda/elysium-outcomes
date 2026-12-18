package hip4

import (
	"testing"
	"time"
)

func TestMarketStreamDefaultConfiguration(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	if stream.store.capacity != defaultSnapshotCapacity {
		t.Fatal("incorrect default snapshot capacity")
	}

	if stream.store.maxAge != defaultSnapshotMaxAge {
		t.Fatal("incorrect default freshness window")
	}

	if len(stream.clients) != 2 {
		t.Fatal("expected two network clients")
	}

	mainnet := stream.clients[Mainnet]
	testnet := stream.clients[Testnet]

	if mainnet.Network() != Mainnet ||
		mainnet.Endpoint() != MainnetWSURL {
		t.Fatal("incorrect mainnet client")
	}

	if testnet.Network() != Testnet ||
		testnet.Endpoint() != TestnetWSURL {
		t.Fatal("incorrect testnet client")
	}

	if mainnet.admission != testnet.admission {
		t.Fatal("network clients do not share admission")
	}

	if stream.store.size() != 0 {
		t.Fatal("new stream contains snapshots")
	}

	if len(stream.registry.desired(Mainnet)) != 0 ||
		len(stream.registry.desired(Testnet)) != 0 {
		t.Fatal("new stream contains subscriptions")
	}

	if stream.store.notifier.size() != 0 {
		t.Fatal("new stream contains watchers")
	}

	if len(stream.store.sessions) != 0 {
		t.Fatal("constructor created snapshot sessions")
	}
}

func TestMarketStreamCustomConfiguration(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{
			SnapshotCapacity: 50,
			SnapshotMaxAge:   5 * time.Second,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if stream.store.capacity != 50 {
		t.Fatal("custom capacity ignored")
	}

	if stream.store.maxAge != 5*time.Second {
		t.Fatal("custom freshness window ignored")
	}
}

func TestMarketStreamInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name string
		cfg  MarketStreamConfig
	}{
		{
			name: "negative capacity",
			cfg: MarketStreamConfig{
				SnapshotCapacity: -1,
			},
		},
		{
			name: "excessive capacity",
			cfg: MarketStreamConfig{
				SnapshotCapacity: 201,
			},
		},
		{
			name: "negative freshness window",
			cfg: MarketStreamConfig{
				SnapshotMaxAge: -time.Second,
			},
		},
		{
			name: "excessive freshness window",
			cfg: MarketStreamConfig{
				SnapshotMaxAge: time.Hour,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stream, err := NewMarketStream(tc.cfg)

			if err == nil || stream != nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestMarketStreamObservation(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	now := time.UnixMilli(1797514930932)

	stream.store.now = func() time.Time {
		return now
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	_, exists := stream.latestObservation(key)

	if exists {
		t.Fatal("unexpected initial observation")
	}

	generation, err := stream.store.beginSession(
		Testnet,
	)
	if err != nil {
		t.Fatal(err)
	}

	book := testStreamSnapshotBook(
		Testnet,
		"#110741",
		uint64(now.UnixMilli()),
	)

	_, err = stream.store.put(
		key, generation, book,
	)
	if err != nil {
		t.Fatal(err)
	}

	observation, exists := stream.latestObservation(
		key,
	)

	if !exists || !observation.Fresh {
		t.Fatal("fresh observation unavailable")
	}

	if observation.Book.Network != Testnet ||
		observation.Book.Coin != "#110741" {
		t.Fatal("observation identity mismatch")
	}

	if observation.Book.Asks()[0].Price != "0.47" {
		t.Fatal("observation price mismatch")
	}

	if observation.Generation != generation {
		t.Fatal("observation generation mismatch")
	}

	if !observation.ReceivedAt.Equal(now) {
		t.Fatal("observation receipt time mismatch")
	}

	// Public observations must not mutate stored state.
	observation.Book.Levels[1][0].Price = "0.99"

	current, _ := stream.latestObservation(key)

	if current.Book.Asks()[0].Price != "0.47" {
		t.Fatal("observation mutated stored state")
	}

	stream.store.endSession(Testnet, generation)

	current, exists = stream.latestObservation(key)

	if !exists || current.Fresh {
		t.Fatal("disconnected observation marked fresh")
	}
}
