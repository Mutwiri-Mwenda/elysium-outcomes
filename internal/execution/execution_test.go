package execution

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

func decimal(s string) hip4.Decimal { return hip4.Decimal(s) }

func TestProcessCrashRecovery(t *testing.T) {
	if dir := os.Getenv("OUTCOMES_SIMULATION_CRASH_DIR"); dir != "" {
		j, err := OpenSimulationJournal(dir)
		if err != nil {
			t.Fatal(err)
		}
		dispatched(t, j, sampleIntent())
		// Exit without Close, application shutdown, or a response observation.
		os.Exit(0)
	}
	dir := filepath.Join(t.TempDir(), "journal")
	child := exec.Command(os.Args[0], "-test.run=^TestProcessCrashRecovery$")
	child.Env = append(os.Environ(), "OUTCOMES_SIMULATION_CRASH_DIR="+dir)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child: %v %s", err, out)
	}
	j, err := OpenSimulationJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r, err := j.Get(sampleIntent().Binding.ClientOrderID)
	if err != nil || r.State != Unknown {
		t.Fatal(r, err)
	}
	if _, err := j.Apply(Event{Kind: "dispatch", At: time.Now(), Binding: r.Intent.Binding}); err == nil {
		t.Fatal("crash led to duplicate dispatch")
	}
}

func FuzzLifecycleInvariants(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7})
	f.Add([]byte{0, 1, 2, 4, 6, 7})
	f.Fuzz(func(t *testing.T, sequence []byte) {
		if len(sequence) > 128 {
			return
		}
		i := sampleIntent()
		now := time.Now().UTC()
		r, err := reduce(nil, Event{Kind: "create", At: now, Binding: i.Binding, Intent: &i})
		if err != nil {
			t.Fatal(err)
		}
		dispatches := 0
		for _, b := range sequence {
			e := Event{At: now, Binding: i.Binding}
			switch b % 8 {
			case 0:
				e.Kind = "await_authorization"
			case 1:
				e.Kind = "authorize"
				e.AuthorizationContext = "simulation:user-confirmed"
			case 2:
				e.Kind = "dispatch"
			case 3:
				e.Kind = "unknown"
			case 4:
				e.Kind = "observe"
				e.State = Open
				e.Filled = "0"
				e.OrderID = "1"
			case 5:
				e.Kind = "observe"
				e.State = PartiallyFilled
				e.Filled = "1.000000000000000001"
				e.OrderID = "1"
			case 6:
				e.Kind = "cancel"
				e.AuthorizationContext = "simulation:user-confirmed"
			case 7:
				e.Kind = "observe"
				e.State = Filled
				e.Filled = i.Quantity
				e.OrderID = "1"
			}
			if b > 127 {
				e.Binding.Network = "mainnet"
			}
			next, err := reduce(&r, e)
			if err != nil {
				continue
			}
			if e.Kind == "dispatch" {
				dispatches++
			}
			if dispatches > 1 {
				t.Fatal("duplicate dispatch")
			}
			if next.Intent != i || next.Mode != "simulation" {
				t.Fatal("binding mutated")
			}
			cmp, _ := next.Filled.Cmp(r.Filled)
			if cmp < 0 {
				t.Fatal("fill regressed")
			}
			cmp, _ = next.Filled.Cmp(i.Quantity)
			if cmp > 0 {
				t.Fatal("overfill")
			}
			r = next
		}
	})
}

func sampleIntent() Intent {
	return Intent{Binding: Binding{Provider: "hyperliquid", Network: "testnet", Owner: "0x1111111111111111111111111111111111111111", Signer: "0x1111111111111111111111111111111111111111", OutcomeID: "62958", Side: 0, AssetID: "100629580", ClientOrderID: "0x1234567890abcdef1234567890abcdef"}, Direction: "buy", TimeInForce: "Gtc", Price: "0.100000000000000001", Quantity: "9007199254740993", ExpiresAt: time.Now().UTC().Add(time.Hour)}
}
func apply(t *testing.T, j *Journal, i Intent, kind string) Record {
	t.Helper()
	e := Event{Kind: kind, Binding: i.Binding, At: time.Now().UTC()}
	if kind == "create" {
		e.Intent = &i
	}
	if kind == "authorize" || kind == "cancel" {
		e.AuthorizationContext = "simulation:user-confirmed"
	}
	r, err := j.Apply(e)
	if err != nil {
		t.Fatal(kind, err)
	}
	return r
}
func dispatched(t *testing.T, j *Journal, i Intent) {
	t.Helper()
	for _, kind := range []string{"create", "await_authorization", "authorize", "dispatch"} {
		apply(t, j, i, kind)
	}
}
func observe(j *Journal, i Intent, state State, filled string) (Record, error) {
	return j.Apply(Event{Kind: "observe", At: time.Now().UTC(), Binding: i.Binding, State: state, Filled: decimal(filled), OrderID: "9007199254740993"})
}

func TestExactInputsAndNamespace(t *testing.T) {
	i := sampleIntent()
	n, err := i.Notional()
	if err != nil || n != "900719925474099.309007199254740993" {
		t.Fatal(n, err)
	}
	for _, mutate := range []func(*Intent){
		func(i *Intent) { i.Binding.AssetID = "629580" }, func(i *Intent) { i.Binding.Side = 2 }, func(i *Intent) { i.Binding.Network = "99801" }, func(i *Intent) { i.Binding.Provider = "auto" },
		func(i *Intent) { i.Price = "1e-2" }, func(i *Intent) { i.Price = "1" }, func(i *Intent) { i.Quantity = "0" }, func(i *Intent) { i.Price = "-0.1" }, func(i *Intent) { i.Quantity = "01" }, func(i *Intent) { i.Quantity = decimal(strings.Repeat("9", 129)) },
		func(i *Intent) { i.Binding.OutcomeID = "18446744073709551615" }, func(i *Intent) { i.Binding.Owner = "0x0000000000000000000000000000000000000000" },
	} {
		bad := i
		mutate(&bad)
		if bad.Validate() == nil {
			t.Fatal("accepted invalid", bad)
		}
	}
}

func TestCrashRecoveryAndBinding(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	j, err := OpenSimulationJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	i := sampleIntent()
	if _, err := j.Get(i.Binding.ClientOrderID); !errors.Is(err, ErrIntentNotFound) {
		t.Fatal(err)
	}
	dispatched(t, j, i)
	if _, err := OpenSimulationJournal(dir); err == nil {
		t.Fatal("second owner accepted")
	}
	if _, err := j.Apply(Event{Kind: "create", At: time.Now(), Intent: &i, Binding: i.Binding}); !errors.Is(err, ErrDuplicate) {
		t.Fatal(err)
	}
	j.Close()
	j, err = OpenSimulationJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r, _ := j.Get(i.Binding.ClientOrderID)
	if r.State != Unknown || r.Mode != "simulation" {
		t.Fatal(r)
	}
	if _, err := j.Apply(Event{Kind: "dispatch", At: time.Now(), Binding: i.Binding}); err == nil {
		t.Fatal("uncertain dispatch repeated")
	}
	for _, mutate := range []func(*Intent){func(i *Intent) { i.Binding.Provider = "elysium" }, func(i *Intent) { i.Binding.Network = "mainnet" }, func(i *Intent) { i.Binding.Owner = "0x2222222222222222222222222222222222222222" }, func(i *Intent) { i.Binding.AssetID = "100629581" }} {
		bad := i
		mutate(&bad)
		if _, err := observe(j, bad, Open, "0"); !errors.Is(err, ErrBinding) {
			t.Fatal("binding accepted", err)
		}
	}
	if _, err := observe(j, i, PartiallyFilled, "2.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := observe(j, i, PartiallyFilled, "2"); err == nil {
		t.Fatal("fill regressed")
	}
	apply(t, j, i, "cancel")
	r, err = observe(j, i, PartiallyFilled, "3.2")
	if err != nil || r.State != CancellationPending {
		t.Fatal(r, err)
	}
	j.Close()
	j, err = OpenSimulationJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r, err = observe(j, i, Filled, i.Quantity.String())
	if err != nil || r.State != Filled || r.Filled != i.Quantity {
		t.Fatal(r, err)
	}
	if _, err := observe(j, i, Cancelled, "3.2"); err == nil {
		t.Fatal("terminal fill overwritten by cancellation")
	}
}

func TestAmbiguousSyncAndTornTailFailClosed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	j, err := OpenSimulationJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	i := sampleIntent()
	for _, k := range []string{"create", "await_authorization", "authorize"} {
		apply(t, j, i, k)
	}
	actual := j.appendSync
	j.appendSync = func(b []byte) error {
		if err := actual(b); err != nil {
			return err
		}
		return errors.New("injected response loss after sync")
	}
	if _, err := j.Apply(Event{Kind: "dispatch", At: time.Now(), Binding: i.Binding}); !errors.Is(err, ErrJournal) {
		t.Fatal(err)
	}
	if _, err := j.Get(i.Binding.ClientOrderID); !errors.Is(err, ErrJournal) {
		t.Fatal("poisoned journal exposed state")
	}
	j.Close()
	j, err = OpenSimulationJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := j.Get(i.Binding.ClientOrderID)
	if r.State != Unknown {
		t.Fatal(r)
	}
	j.Close()
	f, err := os.OpenFile(filepath.Join(dir, "simulation.jsonl"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"sequence":`)
	f.Close()
	if _, err := OpenSimulationJournal(dir); !errors.Is(err, ErrJournal) {
		t.Fatal("torn tail accepted", err)
	}
}

func TestUnauthorizedAndExpiry(t *testing.T) {
	j, err := OpenSimulationJournal(filepath.Join(t.TempDir(), "journal"))
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	i := sampleIntent()
	apply(t, j, i, "create")
	for _, k := range []string{"authorize", "dispatch", "cancel", "observe"} {
		if _, err := j.Apply(Event{Kind: k, At: time.Now(), Binding: i.Binding}); err == nil {
			t.Fatal(k)
		}
	}
	apply(t, j, i, "await_authorization")
	if _, err := j.Apply(Event{Kind: "authorize", At: time.Now(), Binding: i.Binding, AuthorizationContext: "actual-signature"}); err == nil {
		t.Fatal("non simulation auth accepted")
	}
	if _, err := j.Apply(Event{Kind: "expire_before_dispatch", At: i.ExpiresAt, Binding: i.Binding}); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Apply(Event{Kind: "dispatch", At: time.Now(), Binding: i.Binding}); err == nil {
		t.Fatal("expired dispatched")
	}
}

func TestConcurrentDispatchAndCancelledPartialFill(t *testing.T) {
	j, err := OpenSimulationJournal(filepath.Join(t.TempDir(), "journal"))
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	i := sampleIntent()
	for _, k := range []string{"create", "await_authorization", "authorize"} {
		apply(t, j, i, k)
	}
	var wg sync.WaitGroup
	results := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := j.Apply(Event{Kind: "dispatch", At: time.Now(), Binding: i.Binding})
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	accepted := 0
	for err := range results {
		if err == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatal(accepted)
	}
	if _, err := observe(j, i, PartiallyFilled, "0.000000000000000001"); err != nil {
		t.Fatal(err)
	}
	apply(t, j, i, "cancel")
	r, err := observe(j, i, Cancelled, "0.000000000000000001")
	if err != nil || r.Filled != "0.000000000000000001" {
		t.Fatal(r, err)
	}
}

func TestJournalPermissionsAndSymlink(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "simulation.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSimulationJournal(dir); err == nil {
		t.Fatal("symlink accepted")
	}
	dir = t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSimulationJournal(dir); err == nil {
		t.Fatal("public directory accepted")
	}
}

func TestTestnetReservationFsyncFailureDoesNotExposeAuthorization(t *testing.T) {
	j, e := OpenTestnetJournal(filepath.Join(t.TempDir(), "native"))
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	i := sampleIntent()
	i.ApprovalID = "hip4-first-20261217"
	i.Binding.Provider = "hyperliquid"
	i.Binding.Network = hip4.Testnet
	i.Binding.Signer = i.Binding.Owner
	i.Native = NativeAuthorization{Nonce: uint64(i.ExpiresAt.Add(-time.Minute).UnixMilli()), ExpiresAfter: uint64(i.ExpiresAt.UnixMilli()), ActionHash: "0x" + strings.Repeat("1", 64), Digest: "0x" + strings.Repeat("2", 64)}
	j.appendSync = func([]byte) error { return errors.New("simulated fsync failure") }
	if _, e = j.Apply(Event{Kind: "create_testnet_native", At: i.ExpiresAt.Add(-time.Minute), Binding: i.Binding, Intent: &i}); !errors.Is(e, ErrJournal) {
		t.Fatal(e)
	}
	if _, e = j.Get(i.Binding.ClientOrderID); !errors.Is(e, ErrJournal) {
		t.Fatal("poisoned journal exposed evidence", e)
	}
}
