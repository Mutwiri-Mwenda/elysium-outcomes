package hip4

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	defaultSnapshotCapacity = 200
	maxSnapshotBytes        = 1 << 20
	maxSnapshotLevels       = 200
	defaultSnapshotMaxAge   = 15 * time.Second
)

var (
	// ErrSnapshotCapacity indicates that storage capacity cannot admit another observation.
	ErrSnapshotCapacity = errors.New(
		"snapshot store capacity exceeded",
	)

	// ErrSnapshotOutOfOrder rejects a source timestamp older than the stored observation.
	ErrSnapshotOutOfOrder = errors.New(
		"out-of-order market snapshot",
	)

	// ErrSnapshotInactiveSession rejects publication from an obsolete physical connection.
	ErrSnapshotInactiveSession = errors.New(
		"snapshot belongs to an inactive session",
	)

	// ErrSnapshotSize rejects an oversized snapshot.
	ErrSnapshotSize = errors.New(
		"snapshot exceeds size limit",
	)
)

const defaultSnapshotMaxBytes = 16 << 20

type streamSnapshot struct {
	InterestGeneration uint64
	sizeBytes          int
	Book               OrderBook
	ReceivedAt         time.Time
	Generation         uint64
}

type streamSnapshotSession struct {
	connected  bool
	generation uint64
	active     bool
}

type streamSnapshotStore struct {
	notifier   *streamSnapshotNotifier
	now        func() time.Time
	maxBytes   int
	totalBytes int
	mu         sync.RWMutex
	entries    map[streamSubscriptionKey]streamSnapshot
	sessions   map[Network]streamSnapshotSession
	capacity   int
	maxAge     time.Duration
}

func newStreamSnapshotStore(
	capacity int,
	maxAge time.Duration,
) (*streamSnapshotStore, error) {
	if capacity <= 0 ||
		capacity > defaultSnapshotCapacity {
		return nil, fmt.Errorf(
			"invalid snapshot capacity",
		)
	}

	if maxAge <= 0 {
		return nil, fmt.Errorf(
			"invalid snapshot maximum age",
		)
	}

	notifier, err := newStreamSnapshotNotifier(
		defaultSnapshotMaxWatchers,
	)
	if err != nil {
		return nil, err
	}

	return &streamSnapshotStore{
		notifier: notifier,
		now:      time.Now,
		entries: make(
			map[streamSubscriptionKey]streamSnapshot,
		),
		sessions: make(
			map[Network]streamSnapshotSession,
		),
		capacity: capacity,
		maxBytes: defaultSnapshotMaxBytes,
		maxAge:   maxAge,
	}, nil
}

func validSnapshotNetwork(network Network) bool {
	return network == Mainnet || network == Testnet
}

func (s *streamSnapshotStore) beginSession(
	network Network,
) (uint64, error) {
	if !validSnapshotNetwork(network) {
		return 0, fmt.Errorf("invalid snapshot network")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.sessions[network]

	if session.active {
		return 0, fmt.Errorf(
			"snapshot session already active",
		)
	}

	if session.generation == ^uint64(0) {
		return 0, fmt.Errorf(
			"snapshot generation exhausted",
		)
	}

	session.generation++
	session.active = true
	session.connected = false

	s.sessions[network] = session

	return session.generation, nil
}

func (s *streamSnapshotStore) endSession(
	network Network,
	generation uint64,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.sessions[network]

	if session.generation != generation ||
		!session.active {
		return
	}

	session.active = false
	session.connected = false
	s.sessions[network] = session

	s.notifier.publishNetwork(network)
}

func cloneStreamOrderBook(book OrderBook) OrderBook {
	next := book

	for side := range book.Levels {
		if book.Levels[side] == nil {
			continue
		}

		next.Levels[side] = make(
			[]BookLevel,
			len(book.Levels[side]),
		)

		for i, level := range book.Levels[side] {
			level.Price = Decimal(
				strings.Clone(string(level.Price)),
			)

			level.Quantity = Decimal(
				strings.Clone(string(level.Quantity)),
			)

			next.Levels[side][i] = level
		}
	}

	return next
}

func validateStreamSnapshot(
	key streamSubscriptionKey,
	book OrderBook,
) error {
	if !validSnapshotNetwork(key.Network) {
		return fmt.Errorf("invalid snapshot network")
	}

	coin, err := key.Encoding.Coin()
	if err != nil {
		return err
	}

	if book.Network != key.Network ||
		book.Coin != coin {
		return fmt.Errorf(
			"snapshot identity mismatch",
		)
	}

	if book.Time == 0 {
		return fmt.Errorf(
			"snapshot timestamp is required",
		)
	}

	totalLevels := 0
	totalTextBytes := 0

	for _, levels := range book.Levels {
		if levels == nil {
			return fmt.Errorf(
				"snapshot side must not be null",
			)
		}

		if len(levels) > maxSnapshotLevels-totalLevels {
			return ErrSnapshotSize
		}

		totalLevels += len(levels)

		for _, level := range levels {
			for _, value := range []Decimal{
				level.Price,
				level.Quantity,
			} {
				if len(value) >
					maxSnapshotBytes-totalTextBytes {
					return ErrSnapshotSize
				}

				totalTextBytes += len(value)

				if err := value.Validate(); err != nil {
					return err
				}
			}
		}
	}

	data, err := json.Marshal(book)
	if err != nil {
		return err
	}

	if len(data) > maxSnapshotBytes {
		return ErrSnapshotSize
	}

	return nil
}

func (s *streamSnapshotStore) put(
	key streamSubscriptionKey,
	generation uint64,
	book OrderBook,
	interest ...uint64,
) (bool, error) {
	if err := validateStreamSnapshot(
		key,
		book,
	); err != nil {
		return false, err
	}

	data, err := json.Marshal(book)
	if err != nil {
		return false, err
	}

	sizeBytes := len(data)

	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.sessions[key.Network]

	if !session.active ||
		session.generation != generation {
		return false, ErrSnapshotInactiveSession
	}

	now := s.now()

	if err := validateSnapshotTime(
		book.Time,
		now,
		s.maxAge,
	); err != nil {
		return false, err
	}

	previous, exists := s.entries[key]

	if exists {
		if book.Time < previous.Book.Time {
			return false, ErrSnapshotOutOfOrder
		}

		if book.Time == previous.Book.Time {
			if !equalSnapshotBooks(previous.Book, book) {
				return false, ErrSnapshotTimestampConflict
			}

			// Replayed observations must not refresh
			// receipt time or connection generation.
			return false, nil
		}
	}

	if !exists && len(s.entries) >= s.capacity {
		return false, ErrSnapshotCapacity
	}

	if sizeBytes > s.maxBytes {
		return false, ErrSnapshotSize
	}

	previousBytes := 0
	if exists {
		previousBytes = previous.sizeBytes
	}

	for s.totalBytes-previousBytes+sizeBytes > s.maxBytes {
		if !s.evictOldestLocked(key) {
			return false, ErrSnapshotCapacity
		}
	}

	s.totalBytes -= previousBytes
	s.totalBytes += sizeBytes

	interestGeneration := uint64(0)
	if len(interest) > 0 {
		interestGeneration = interest[0]
	}
	s.entries[key] = streamSnapshot{
		InterestGeneration: interestGeneration,
		sizeBytes:          sizeBytes,
		Book:               cloneStreamOrderBook(book),
		ReceivedAt:         now,
		Generation:         generation,
	}

	s.notifier.publish(key)

	return true, nil
}

func (s *streamSnapshotStore) get(
	key streamSubscriptionKey,
) (streamSnapshot, bool, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	snapshot, exists := s.entries[key]

	if !exists {
		return streamSnapshot{}, false, false
	}

	session := s.sessions[key.Network]

	fresh := session.active &&
		session.generation == snapshot.Generation &&
		snapshotTimeFresh(snapshot, s.now(), s.maxAge)

	snapshot.Book = cloneStreamOrderBook(
		snapshot.Book,
	)

	return snapshot, true, fresh
}

func (s *streamSnapshotStore) remove(
	key streamSubscriptionKey,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.removeLocked(key)
}

func (s *streamSnapshotStore) size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.entries)
}

// removeLocked requires the caller to hold the store mutex.
func (s *streamSnapshotStore) removeLocked(
	key streamSubscriptionKey,
) {
	snapshot, exists := s.entries[key]
	if !exists {
		return
	}

	s.totalBytes -= snapshot.sizeBytes
	delete(s.entries, key)

	s.notifier.publish(key)
}

// evictOldestLocked removes the oldest received snapshot,
// excluding the entry currently being replaced.
func (s *streamSnapshotStore) evictOldestLocked(
	protected streamSubscriptionKey,
) bool {
	var oldestKey streamSubscriptionKey
	var oldest streamSnapshot
	found := false

	for key, snapshot := range s.entries {
		if key == protected {
			continue
		}

		older := snapshot.ReceivedAt.Before(
			oldest.ReceivedAt,
		)

		tied := snapshot.ReceivedAt.Equal(
			oldest.ReceivedAt,
		)

		precedes := key.Network < oldestKey.Network ||
			(key.Network == oldestKey.Network &&
				key.Encoding < oldestKey.Encoding)

		if !found || older || (tied && precedes) {
			oldestKey = key
			oldest = snapshot
			found = true
		}
	}

	if !found {
		return false
	}

	s.removeLocked(oldestKey)
	return true
}

func (s *streamSnapshotStore) bytesUsed() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.totalBytes
}

func (s *streamSnapshotStore) markConnected(network Network, generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.sessions[network]
	if session.active && session.generation == generation {
		session.connected = true
		s.sessions[network] = session
		s.notifier.publishNetwork(network)
	}
}
func (s *streamSnapshotStore) connection(network Network) (bool, uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session := s.sessions[network]
	return session.active && session.connected, session.generation
}
