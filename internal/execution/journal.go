package execution

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const maxJournalBytes = 16 << 20
const maxEventBytes = 16 << 10
const maxIntents = 1000

// Journal exclusively owns a POSIX local lifecycle journal. It deliberately
// fails closed on a torn tail, malformed event, ambiguous append or fsync error.
// Never share it via network filesystems or use it as a financial ledger.
type Journal struct {
	testnet    bool
	mu         sync.Mutex
	file       *os.File
	records    map[string]Record
	seq        uint64
	bytes      int64
	poisoned   bool
	appendSync func([]byte) error
	nonces     map[string]uint64
}

type journalEntry struct {
	Sequence uint64 `json:"sequence"`
	Event    Event  `json:"event"`
}

func OpenSimulationJournal(dir string) (*Journal, error) { return openJournal(dir, false) }

// OpenTestnetJournal owns a distinct real-testnet journal; offline records cannot be promoted.
func OpenTestnetJournal(dir string) (*Journal, error) { return openJournal(dir, true) }
func openJournal(dir string, testnet bool) (*Journal, error) {
	name := "simulation.jsonl"
	if testnet {
		name = "testnet.jsonl"
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("%w: directory", ErrJournal)
	}
	d, err := os.Lstat(dir)
	if err != nil || !d.IsDir() || d.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("%w: private directory required", ErrJournal)
	}
	fd, err := syscall.Open(filepath.Join(dir, name), syscall.O_CREAT|syscall.O_RDWR|syscall.O_APPEND|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, fmt.Errorf("%w: open", ErrJournal)
	}
	f := os.NewFile(uintptr(fd), name)
	fail := func() (*Journal, error) { f.Close(); return nil, ErrJournal }
	if syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return fail()
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > maxJournalBytes {
		return fail()
	}
	// Persist creation before any record can be accepted.
	directory, err := os.Open(dir)
	if err != nil {
		return fail()
	}
	err = directory.Sync()
	directory.Close()
	if err != nil {
		return fail()
	}
	j := &Journal{testnet: testnet, file: f, records: map[string]Record{}, bytes: info.Size(), nonces: map[string]uint64{}}
	j.appendSync = func(data []byte) error {
		n, err := f.Write(data)
		if err != nil {
			return err
		}
		if n != len(data) {
			return io.ErrShortWrite
		}
		return f.Sync()
	}
	reader := bufio.NewReaderSize(f, maxEventBytes)
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			break
		}
		if err != nil || len(line) > maxEventBytes {
			return fail()
		}
		var entry journalEntry
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&entry) != nil || decoder.Decode(new(any)) != io.EOF || entry.Sequence != j.seq+1 {
			return fail()
		}
		if _, err := j.apply(entry.Event, false); err != nil {
			return fail()
		}
		j.seq++
	}
	// A persisted dispatch or cancellation with no terminal observation remains
	// ambiguous after a restart. This recovery never invokes a submission.
	for _, r := range j.records {
		if r.State == Submitting || r.State == CancellationPending {
			if _, err := j.Apply(Event{Kind: "unknown", At: time.Now().UTC(), Binding: r.Intent.Binding}); err != nil {
				return fail()
			}
		}
	}
	return j, nil
}

func (j *Journal) apply(e Event, persist bool) (Record, error) {
	id := e.Binding.ClientOrderID
	previous, exists := j.records[id]
	var ptr *Record
	if exists {
		ptr = &previous
		if e.Kind == "create" || e.Kind == "create_native" || e.Kind == "create_testnet_native" {
			return Record{}, ErrDuplicate
		}
	}
	if !exists && ((e.Kind != "create" && e.Kind != "create_native" && e.Kind != "create_testnet_native") || len(j.records) >= maxIntents) {
		return Record{}, ErrInvalid
	}
	if (!exists && j.testnet != (e.Kind == "create_testnet_native")) || (exists && j.testnet != (previous.Mode == "testnet_native")) {
		return Record{}, ErrInvalid
	}
	if e.Kind == "create_testnet_native" && e.Intent != nil {
		for _, prior := range j.records {
			if prior.Intent.ApprovalID == e.Intent.ApprovalID || (prior.Intent.Binding.Owner == e.Intent.Binding.Owner && prior.State != Filled && prior.State != Cancelled && prior.State != Rejected && prior.State != Expired) {
				return Record{}, ErrDuplicate
			}
		}
	}
	next, err := reduce(ptr, e)
	if err != nil {
		return Record{}, err
	}
	// Strictly increasing per native signer/network within this exclusively
	// owned journal. This does not coordinate another browser/native application.
	auth := NativeAuthorization{}
	if e.Kind == "create_native" || e.Kind == "create_testnet_native" || e.Kind == "prepare_cancel" {
		auth = next.Intent.Native
		if e.Kind == "prepare_cancel" {
			auth = e.Native
		}
	} else if e.Kind == "cancel" && next.Mode == "offline_native" {
		auth = e.Native
	}
	nonceKey := string(next.Intent.Binding.Network) + ":" + next.Intent.Binding.Signer
	if auth.Valid() && auth.Nonce <= j.nonces[nonceKey] {
		return Record{}, ErrDuplicate
	}
	if persist {
		body, err := json.Marshal(journalEntry{j.seq + 1, e})
		if err != nil {
			return Record{}, ErrInvalid
		}
		body = append(body, '\n')
		if len(body) > maxEventBytes || j.bytes+int64(len(body)) > maxJournalBytes {
			return Record{}, ErrJournal
		}
		if err := j.appendSync(body); err != nil {
			j.poisoned = true
			return Record{}, ErrJournal
		}
		j.seq++
		j.bytes += int64(len(body))
	}
	j.records[id] = next
	if auth.Valid() {
		j.nonces[nonceKey] = auth.Nonce
	}
	return next, nil
}

// Apply writes and syncs an accepted event before exposing its resulting state.
// No transport callback exists; the adapter must persist dispatch before sending.
func (j *Journal) Apply(e Event) (Record, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.file == nil || j.poisoned {
		return Record{}, ErrJournal
	}
	return j.apply(e, true)
}

// Get distinguishes absence from unavailable recovery evidence. Callers must
// never interpret a poisoned or closed journal as proof of non-submission.
func (j *Journal) Get(id string) (Record, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.file == nil || j.poisoned {
		return Record{}, ErrJournal
	}
	r, ok := j.records[id]
	if !ok {
		return Record{}, ErrIntentNotFound
	}
	return r, nil
}

func (j *Journal) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.file == nil {
		return nil
	}
	err := j.file.Close()
	j.file = nil
	return err
}

// Records returns a copy for recovery and the single-order approval budget.
func (j *Journal) Records() ([]Record, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.file == nil || j.poisoned {
		return nil, ErrJournal
	}
	out := make([]Record, 0, len(j.records))
	for _, r := range j.records {
		out = append(out, r)
	}
	return out, nil
}

// NextNonce is used under the session's prepare lock; creation/reservation fsyncs before returning typed data.
func (j *Journal) NextNonce(network string, signer string, now uint64) (uint64, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.file == nil || j.poisoned {
		return 0, ErrJournal
	}
	if last := j.nonces[network+":"+signer]; now <= last {
		now = last + 1
	}
	return now, nil
}

// IsTestnet identifies the dedicated journal mode; offline evidence cannot be promoted into a real session.
func (j *Journal) IsTestnet() bool { return j.testnet }
