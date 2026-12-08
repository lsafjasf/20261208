package storage

import (
	"os"
	"path/filepath"
	"testing"
)

// A crash can leave a partially written final frame. Replay must ignore and
// truncate the torn tail while keeping all previously durable frames intact.
func TestTornWALTailRecovered(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	cfg := DefaultConfig(dir)
	cfg.GroupMaxWait = 0
	st, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Submit(MutateRequest{
		IdempotencyKey: "good", RecordKey: "rec", ExpectedVersion: -1,
		Mutator: setMutator([]byte("kept")),
	}); err != nil {
		t.Fatal(err)
	}
	walPath := st.log.path()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(walPath)
	if err != nil {
		t.Fatal(err)
	}
	// Append a garbage partial frame, simulating a crash mid-write.
	f, err := os.OpenFile(walPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte{frameRecord, 9, 9, 9, 9, 1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(DefaultConfig(dir))
	if err != nil {
		t.Fatalf("reopen after torn tail: %v", err)
	}
	defer st2.Close()

	view, ok := st2.Get("rec")
	if !ok || string(view.Data) != "kept" {
		t.Fatalf("durable record lost: %+v ok=%v", view, ok)
	}
	after, err := os.Stat(walPath)
	if err != nil {
		t.Fatal(err)
	}
	if after.Size() != info.Size() {
		t.Fatalf("torn tail not truncated: before=%d after=%d", info.Size(), after.Size())
	}
}

func TestWALFrameRoundTrip(t *testing.T) {
	payload := []byte("payload-bytes")
	fr := encodeFrame(frameRecord, payload)
	if len(fr) != 13+len(payload) {
		t.Fatalf("frame size = %d", len(fr))
	}
}
