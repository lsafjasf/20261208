package storage

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	cfg := DefaultConfig(filepath.Join(t.TempDir(), "data"))
	cfg.GroupMaxWait = 0
	st, err := Open(cfg)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func setMutator(next []byte) func([]byte) ([]byte, error) {
	return func(_ []byte) ([]byte, error) { return next, nil }
}

// Two clients read the same version; the second commit must surface a conflict
// instead of silently overwriting the first.
func TestOptimisticConflictDetected(t *testing.T) {
	st := openTestStore(t)

	oc, err := st.Submit(MutateRequest{
		IdempotencyKey:  "k1",
		RecordKey:       "rec",
		ExpectedVersion: -1,
		Mutator:         setMutator([]byte("v1")),
	})
	if err != nil || oc.Status != "ok" || oc.Version != 1 {
		t.Fatalf("create: %+v err=%v", oc, err)
	}

	// Both clients read version 1 and submit different updates.
	first, err := st.Submit(MutateRequest{
		IdempotencyKey: "k2", RecordKey: "rec", ExpectedVersion: 1,
		Mutator: setMutator([]byte("v2")),
	})
	if err != nil || first.Status != "ok" || first.Version != 2 {
		t.Fatalf("first update: %+v err=%v", first, err)
	}
	second, err := st.Submit(MutateRequest{
		IdempotencyKey: "k3", RecordKey: "rec", ExpectedVersion: 1,
		Mutator: setMutator([]byte("v3")),
	})
	if err != nil {
		t.Fatalf("second update err: %v", err)
	}
	if !second.IsConflict() {
		t.Fatalf("expected conflict, got %+v", second)
	}
	if second.Version != 2 {
		t.Fatalf("conflict must report current version 2, got %d", second.Version)
	}

	view, ok := st.Get("rec")
	if !ok || string(view.Data) != "v2" || view.Version != 2 {
		t.Fatalf("record silently overwritten: %+v ok=%v", view, ok)
	}
}

// Replaying the same idempotency key returns the stored outcome and never runs
// the mutator again, so side effects cannot be duplicated.
func TestIdempotentReplayNoDuplicateSideEffect(t *testing.T) {
	st := openTestStore(t)
	executions := 0
	mut := func(_ []byte) ([]byte, error) {
		executions++
		return []byte("x"), nil
	}
	req := MutateRequest{
		IdempotencyKey: "idem-1", RecordKey: "r", ExpectedVersion: -1, Mutator: mut,
	}
	for i := 0; i < 5; i++ {
		oc, err := st.Submit(req)
		if err != nil || oc.Status != "ok" || oc.Version != 1 {
			t.Fatalf("attempt %d: %+v err=%v", i, oc, err)
		}
	}
	if executions != 1 {
		t.Fatalf("mutator ran %d times, want exactly 1", executions)
	}
	if st.Snapshot().Replays != 4 {
		t.Fatalf("expected 4 replays, got %d", st.Snapshot().Replays)
	}
}

// Concurrent retries of one key share a single execution even when they arrive
// inside the same group-commit window.
func TestConcurrentInFlightDedup(t *testing.T) {
	st := openTestStore(t)
	var executions int64
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			oc, err := st.Submit(MutateRequest{
				IdempotencyKey:  "same-key",
				RecordKey:       "rec",
				ExpectedVersion: -1,
				Mutator: func(_ []byte) ([]byte, error) {
					executions++
					return []byte("v"), nil
				},
			})
			if err != nil || oc.Status != "ok" {
				t.Errorf("submit: %+v err=%v", oc, err)
			}
		}()
	}
	wg.Wait()
	if executions != 1 {
		t.Fatalf("expected single execution, got %d", executions)
	}
	view, _ := st.Get("rec")
	if view.Version != 1 {
		t.Fatalf("expected version 1, got %d", view.Version)
	}
}

// A business error is a terminal, deduplicated outcome: retries return the same
// error and the mutator is not re-run.
func TestBusinessErrorIsIdempotent(t *testing.T) {
	st := openTestStore(t)
	bizErr := errors.New("boom")
	runs := 0
	req := MutateRequest{
		IdempotencyKey: "be", RecordKey: "r", ExpectedVersion: -1,
		Mutator: func(_ []byte) ([]byte, error) {
			runs++
			return nil, bizErr
		},
	}
	for i := 0; i < 3; i++ {
		oc, err := st.Submit(req)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		if oc.Status != "business_error" || oc.BizError != "boom" {
			t.Fatalf("got %+v", oc)
		}
	}
	if runs != 1 {
		t.Fatalf("mutator ran %d times, want 1", runs)
	}
}

// State and idempotency survive a full close/open cycle, and a replay after
// restart still does not re-execute.
func TestRestartRecoveryAndReplay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	cfg := DefaultConfig(dir)
	cfg.GroupMaxWait = 0
	st, err := Open(cfg)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	runs := 0
	mut := func(_ []byte) ([]byte, error) {
		runs++
		return []byte("durable"), nil
	}
	if _, err = st.Submit(MutateRequest{
		IdempotencyKey: "persist", RecordKey: "rec", ExpectedVersion: -1, Mutator: mut,
	}); err != nil {
		t.Fatal(err)
	}
	if err = st.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(DefaultConfig(dir))
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()

	view, ok := st2.Get("rec")
	if !ok || string(view.Data) != "durable" || view.Version != 1 {
		t.Fatalf("record lost after restart: %+v ok=%v", view, ok)
	}
	oc, err := st2.Submit(MutateRequest{
		IdempotencyKey: "persist", RecordKey: "rec", ExpectedVersion: -1, Mutator: mut,
	})
	if err != nil || oc.Status != "ok" || oc.Version != 1 {
		t.Fatalf("replay after restart: %+v err=%v", oc, err)
	}
	if runs != 1 {
		t.Fatalf("mutator re-ran after restart, runs=%d", runs)
	}
}

// Compaction (snapshot + WAL rewrite) followed by more commits and a restart
// must converge on the exact same state without double-applying old frames.
func TestCompactionThenRestartNoDoubleApply(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	cfg := DefaultConfig(dir)
	cfg.CompactionWALBytes = 1 // force compaction on every commit
	cfg.GroupMaxWait = 0
	st, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 10; i++ {
		oc, err := st.Submit(MutateRequest{
			IdempotencyKey:  fmt.Sprintf("k%d", i),
			RecordKey:       "counter",
			ExpectedVersion: int64(i - 1),
			Mutator:         setMutator([]byte(fmt.Sprintf("v%d", i))),
		})
		if err != nil || oc.Status != "ok" {
			t.Fatalf("commit %d: %+v err=%v", i, oc, err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st2, err := Open(DefaultConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	view, ok := st2.Get("counter")
	if !ok || view.Version != 10 || string(view.Data) != "v10" {
		t.Fatalf("state after compaction+restart wrong: %+v ok=%v", view, ok)
	}
}

// A brand-new key beyond the retention cap is rejected with backpressure while
// existing keys keep replaying.
func TestDedupCapBackpressure(t *testing.T) {
	st := openTestStore(t)
	st.cfg.DedupCacheEntries = 2
	for i, key := range []string{"a", "b"} {
		if _, err := st.Submit(MutateRequest{
			IdempotencyKey: key, RecordKey: "r", ExpectedVersion: -1,
			Mutator: setMutator([]byte("x")),
		}); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	if _, err := st.Submit(MutateRequest{
		IdempotencyKey: "new", RecordKey: "r", ExpectedVersion: -1,
		Mutator: setMutator([]byte("x")),
	}); !errors.Is(err, ErrIdemLimit) {
		t.Fatalf("expected ErrIdemLimit, got %v", err)
	}
	// Existing key still replays despite the cap.
	oc, err := st.Submit(MutateRequest{
		IdempotencyKey: "a", RecordKey: "r", ExpectedVersion: -1,
		Mutator: setMutator([]byte("x")),
	})
	if err != nil || oc.Status != "ok" {
		t.Fatalf("replay blocked at cap: %+v err=%v", oc, err)
	}
}

// With a tiny bounded queue, a burst larger than the capacity yields explicit
// ErrBusy rejections instead of unbounded buffering. Rejected requests are
// retryable and counted; accepted ones still commit exactly-once.
func TestBoundedQueueBackpressure(t *testing.T) {
	cfg := DefaultConfig(filepath.Join(t.TempDir(), "data"))
	cfg.MaxQueue = 2
	cfg.GroupMaxWait = 20 * time.Millisecond
	st, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var wg sync.WaitGroup
	var busy, ok int
	var mu sync.Mutex
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := st.Submit(MutateRequest{
				IdempotencyKey:  fmt.Sprintf("k-%d", i),
				RecordKey:       fmt.Sprintf("rec-%d", i),
				ExpectedVersion: -1,
				Mutator:         setMutator([]byte("x")),
			})
			mu.Lock()
			defer mu.Unlock()
			if errors.Is(err, ErrBusy) {
				busy++
			} else if err == nil {
				ok++
			} else {
				t.Errorf("unexpected err: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if busy == 0 {
		t.Fatal("expected some ErrBusy rejections under a capacity-2 queue")
	}
	if ok+busy != 200 {
		t.Fatalf("every request must be accepted or explicitly rejected: ok=%d busy=%d", ok, busy)
	}
}
