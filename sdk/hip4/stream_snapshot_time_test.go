package hip4

import (
	"errors"
	"testing"
	"time"
)

func TestStreamSnapshotTimeValidation(t *testing.T) {
	now := time.UnixMilli(1797514930932)
	maxAge := 15 * time.Second

	tests := []struct {
		name      string
		timestamp uint64
		expected  error
	}{
		{
			name:      "current",
			timestamp: uint64(now.UnixMilli()),
		},
		{
			name: "recent",
			timestamp: uint64(
				now.Add(-5 * time.Second).UnixMilli(),
			),
		},
		{
			name: "expired",
			timestamp: uint64(
				now.Add(-16 * time.Second).UnixMilli(),
			),
			expected: ErrSnapshotExpired,
		},
		{
			name: "expiration boundary",
			timestamp: uint64(
				now.Add(-15 * time.Second).UnixMilli(),
			),
			expected: ErrSnapshotExpired,
		},
		{
			name: "tolerated clock skew",
			timestamp: uint64(
				now.Add(time.Second).UnixMilli(),
			),
		},
		{
			name: "future timestamp",
			timestamp: uint64(
				now.Add(3 * time.Second).UnixMilli(),
			),
			expected: ErrSnapshotFutureTimestamp,
		},
		{
			name:      "overflow",
			timestamp: ^uint64(0),
			expected:  ErrSnapshotFutureTimestamp,
		},
		{
			name:      "zero timestamp",
			timestamp: 0,
			expected:  ErrSnapshotFutureTimestamp,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSnapshotTime(
				tc.timestamp,
				now,
				maxAge,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					err,
				)
			}
		})
	}
}

func TestStreamSnapshotTimeFreshness(t *testing.T) {
	now := time.UnixMilli(1797514930932)
	maxAge := 15 * time.Second

	snapshot := streamSnapshot{
		Book: testStreamSnapshotBook(
			Testnet,
			"#110741",
			uint64(now.UnixMilli()),
		),
		ReceivedAt: now,
		Generation: 1,
	}

	if !snapshotTimeFresh(snapshot, now, maxAge) {
		t.Fatal("current snapshot marked stale")
	}

	// A recent receipt cannot refresh old upstream data.
	snapshot.Book.Time = uint64(
		now.Add(-16 * time.Second).UnixMilli(),
	)

	if snapshotTimeFresh(snapshot, now, maxAge) {
		t.Fatal("delayed upstream snapshot marked fresh")
	}

	snapshot.Book.Time = uint64(now.UnixMilli())

	// Recent source data cannot override an old receipt.
	snapshot.ReceivedAt = now.Add(-16 * time.Second)

	if snapshotTimeFresh(snapshot, now, maxAge) {
		t.Fatal("expired receipt marked fresh")
	}

	snapshot.ReceivedAt = now.Add(time.Second)

	if snapshotTimeFresh(snapshot, now, maxAge) {
		t.Fatal("future receipt marked fresh")
	}

	snapshot.ReceivedAt = now
	snapshot.Book.Time = uint64(
		now.Add(3 * time.Second).UnixMilli(),
	)

	if snapshotTimeFresh(snapshot, now, maxAge) {
		t.Fatal("future source timestamp marked fresh")
	}
}

func TestStreamSnapshotTimeConflicts(t *testing.T) {
	first := testStreamSnapshotBook(
		Testnet,
		"#110741",
		1797514930932,
	)

	second := cloneStreamOrderBook(first)

	if !equalSnapshotBooks(first, second) {
		t.Fatal("identical snapshots differ")
	}

	second.Levels[1][0].Price = "0.48"

	if equalSnapshotBooks(first, second) {
		t.Fatal("conflicting price not detected")
	}

	second = cloneStreamOrderBook(first)
	second.Levels[1][0].Quantity = "83.0"

	if equalSnapshotBooks(first, second) {
		t.Fatal("conflicting quantity not detected")
	}

	second = cloneStreamOrderBook(first)
	second.Levels[1][0].OrderCount = 2

	if equalSnapshotBooks(first, second) {
		t.Fatal("conflicting order count not detected")
	}

	second = cloneStreamOrderBook(first)
	second.Network = Mainnet

	if equalSnapshotBooks(first, second) {
		t.Fatal("different networks considered identical")
	}

	second = cloneStreamOrderBook(first)
	second.Time++

	if equalSnapshotBooks(first, second) {
		t.Fatal("different timestamps considered identical")
	}
}
