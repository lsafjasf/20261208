package archive_test

import (
	"errors"
	"strings"
	"testing"

	"archiveentity/internal/archive"
	"archiveentity/internal/mockdata"
	"archiveentity/internal/model"
)

func TestReplayCreatesIndependentEntitiesAndIsIdempotent(t *testing.T) {
	svc, _ := newService(t)
	res := replayMock(t, svc)
	if res.AlreadyKnown || res.AddedRecords != 13 || res.AddedEntities != 13 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	st := loadState(t, svc)
	active := 0
	for _, e := range st.Entities {
		if e.Status != model.StatusActive {
			continue
		}
		active++
		if e.Origin != "record" || len(e.RecordIDs) != 1 {
			t.Fatalf("entity %s was auto-merged: %+v", e.ID, e)
		}
	}
	if active != 13 {
		t.Fatalf("active entities=%d want 13 independent records", active)
	}

	beforeRevisions := len(st.Revisions)
	second, err := svc.Import(mockdata.ReplayJSON, "test-mock")
	if err != nil {
		t.Fatal(err)
	}
	if !second.AlreadyKnown {
		t.Fatalf("second replay should be known: %+v", second)
	}
	st = loadState(t, svc)
	if len(st.Records) != 13 || len(st.Revisions) != beforeRevisions {
		t.Fatalf("replay changed facts: records=%d revisions=%d", len(st.Records), len(st.Revisions))
	}
}

func TestImportRejectsUntraceableRecords(t *testing.T) {
	svc, _ := newService(t)
	fixture := []byte(`{
	  "batch":{"id":"bad","title":"bad"},
	  "sources":[],
	  "records":[{"id":"r1","kind":"person","name":"李伟","sourceId":"missing","context":"ctx","time":{"text":"1912","startYear":1912,"endYear":1912}}]
	}`)
	_, err := svc.Import(fixture, "bad")
	if err == nil || !strings.Contains(err.Error(), "untraceable") {
		t.Fatalf("expected untraceable rejection, got %v", err)
	}
	st := loadState(t, svc)
	if len(st.Records) != 0 || len(st.Entities) != 0 {
		t.Fatalf("invalid import changed state: records=%d entities=%d", len(st.Records), len(st.Entities))
	}
}

func TestSameBatchDifferentContentIsRejected(t *testing.T) {
	svc, _ := newService(t)
	_, err := svc.Import(mockdata.ReplayJSON, "one")
	if err != nil {
		t.Fatal(err)
	}
	modified := []byte(strings.Replace(string(mockdata.ReplayJSON), "跨年代同名人物与简写地名重放", "changed title", 1))
	_, err = svc.Import(modified, "two")
	if !errors.Is(err, archive.ErrConflict) {
		t.Fatalf("expected batch conflict, got %v", err)
	}
}
