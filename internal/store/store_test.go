package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"peerreview/internal/domain"
	"peerreview/internal/mock"
)

func TestSaveAndLoadRoundTripLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	st := New(dir)
	work := mock.InitialWork(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	state := &domain.State{Works: []domain.Work{work}}
	if err := st.Save(state); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		st.StatePath(), st.TransferAnchorsPath(), st.ExpiryDecisionsPath(),
		st.ScoreHistoryPath(), st.IdentityAnchorsPath(),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
	if got := filepath.Base(st.StatePath()); got != "state.json" {
		t.Fatalf("state path=%s", got)
	}

	loaded, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Works) != 1 || loaded.Works[0].ID != mock.WorkID {
		t.Fatalf("round trip lost work: %+v", loaded.Works)
	}
	if loaded.Transfers == nil || loaded.ScoreHistory == nil || loaded.Reviews == nil {
		t.Fatalf("nil slices after load: %+v", loaded)
	}
}
