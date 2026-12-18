package hip4

import (
	"errors"
	"time"
)

const defaultSnapshotFutureTolerance = 2 * time.Second

var (
	// ErrSnapshotFutureTimestamp rejects invalid or excessively future source time.
	ErrSnapshotFutureTimestamp = errors.New(
		"snapshot timestamp is too far in the future",
	)

	// ErrSnapshotExpired rejects an expired source observation.
	ErrSnapshotExpired = errors.New(
		"upstream snapshot has expired",
	)

	// ErrSnapshotTimestampConflict rejects different content at an identical source timestamp.
	ErrSnapshotTimestampConflict = errors.New(
		"conflicting snapshots share a timestamp",
	)
)

// snapshotSourceTime converts the native millisecond
// timestamp without overflowing the signed conversion.
func snapshotSourceTime(timestamp uint64) (time.Time, error) {
	if timestamp == 0 ||
		timestamp > uint64(1<<63-1) {
		return time.Time{}, ErrSnapshotFutureTimestamp
	}

	return time.UnixMilli(int64(timestamp)), nil
}

func validateSnapshotTime(
	timestamp uint64,
	now time.Time,
	maxAge time.Duration,
) error {
	sourceTime, err := snapshotSourceTime(timestamp)
	if err != nil {
		return err
	}

	if sourceTime.After(
		now.Add(defaultSnapshotFutureTolerance),
	) {
		return ErrSnapshotFutureTimestamp
	}

	if now.Sub(sourceTime) >= maxAge {
		return ErrSnapshotExpired
	}

	return nil
}

func snapshotTimeFresh(
	snapshot streamSnapshot,
	now time.Time,
	maxAge time.Duration,
) bool {
	receiptAge := now.Sub(snapshot.ReceivedAt)

	if receiptAge < 0 || receiptAge >= maxAge {
		return false
	}

	return validateSnapshotTime(
		snapshot.Book.Time,
		now,
		maxAge,
	) == nil
}

func equalSnapshotBooks(a, b OrderBook) bool {
	if a.Network != b.Network ||
		a.Coin != b.Coin ||
		a.Time != b.Time {
		return false
	}

	for side := range a.Levels {
		if len(a.Levels[side]) != len(b.Levels[side]) {
			return false
		}

		for i, level := range a.Levels[side] {
			other := b.Levels[side][i]

			if level.Price != other.Price ||
				level.Quantity != other.Quantity ||
				level.OrderCount != other.OrderCount {
				return false
			}
		}
	}

	return true
}
