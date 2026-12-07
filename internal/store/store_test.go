package store

import (
	"errors"
	"testing"

	"outlierreview/internal/domain"
)

func TestLoadMissingReturnsSentinel(t *testing.T) {
	st := New(t.TempDir())
	if _, err := st.Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSaveAndReloadPreservesOriginalValue(t *testing.T) {
	st := New(t.TempDir())
	state := domain.NewState()
	rec := domain.Record{
		ID:       "x1",
		Field:    "amount",
		Original: domain.ParseNumber("NaN"),
	}
	state.Records["x1"] = rec
	state.Candidates["x1"] = domain.Candidate{RecordID: "x1", Value: rec.Original}

	if err := st.Save(state); err != nil {
		t.Fatalf("save: %v", err)
	}
	reloaded, err := st.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got := reloaded.Candidates["x1"].Value
	want := state.Candidates["x1"].Value
	if !got.Equal(want) {
		t.Fatalf("reloaded value = %+v, want %+v", got, want)
	}
}
