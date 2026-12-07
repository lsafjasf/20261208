package replay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dstdayledger/internal/ledger"
	"dstdayledger/internal/model"
)

func TestRunWritesVersionedArtifacts(t *testing.T) {
	dir := t.TempDir()
	result, err := Run(dir)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(result.Files) != 7 {
		t.Fatalf("artifact count = %d, want 7", len(result.Files))
	}
	for _, path := range result.Files {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("artifact missing %s: %v", path, err)
		}
	}

	var original model.CoordinateDocument
	if err := ledger.ReadJSON(filepath.Join(dir, OriginalCoordinatesFile), &original); err != nil {
		t.Fatalf("read original: %v", err)
	}
	if len(original.Coordinates) != 49 {
		t.Fatalf("persisted original coordinates = %d, want 49", len(original.Coordinates))
	}

	var revisions model.RevisionDocument
	if err := ledger.ReadJSON(filepath.Join(dir, RevisionSequenceFile), &revisions); err != nil {
		t.Fatalf("read revisions: %v", err)
	}
	if len(revisions.Revisions) != 3 || revisions.SequenceCount != 3 {
		t.Fatalf("revisions = %+v", revisions)
	}
	for _, revision := range revisions.Revisions {
		if revision.CoordinatesRewritten {
			t.Fatalf("revision %s must not rewrite coordinates", revision.RevisionID)
		}
	}
	manualRevision := revisions.Revisions[2]
	if manualRevision.NewCoordinate == nil || manualRevision.NewCoordinate.RecordKind != model.RecordKindManualAddition {
		t.Fatalf("manual revision must append a manual coordinate record: %+v", manualRevision.NewCoordinate)
	}

	var v1 model.SummaryVersion
	if err := ledger.ReadJSON(filepath.Join(dir, SummaryV1File), &v1); err != nil {
		t.Fatalf("read v1: %v", err)
	}
	if v1.BasedOnVersionID != "" {
		t.Fatalf("v1 must be the root version, based on %q", v1.BasedOnVersionID)
	}
	assertDay(t, &v1, mockZoneName(), "2026-03-08", 23, 1, 0, 5086, 0, 5086)
	assertDay(t, &v1, mockZoneName(), "2026-11-01", 25, 0, 2, 5322, 0, 5322)

	var v2 model.SummaryVersion
	if err := ledger.ReadJSON(filepath.Join(dir, SummaryV2File), &v2); err != nil {
		t.Fatalf("read v2: %v", err)
	}
	assertDay(t, &v2, "Asia/Shanghai", "2026-03-08", 23, 1, 0, 5086, 0, 5086)
	assertDay(t, &v2, "Asia/Shanghai", "2026-10-31", 1, 0, 0, 102, 0, 102)
	assertDay(t, &v2, "Asia/Shanghai", "2026-11-01", 24, 0, 2, 5220, 0, 5220)

	var v3 model.SummaryVersion
	if err := ledger.ReadJSON(filepath.Join(dir, SummaryV3File), &v3); err != nil {
		t.Fatalf("read v3: %v", err)
	}
	assertDay(t, &v3, mockZoneName(), "2026-11-01", 27, 0, 4, 5322, 20, 5342)
	if len(v3.AppliedRevisionIDs) != 2 {
		t.Fatalf("applied revisions = %v, want REV-002 and REV-003", v3.AppliedRevisionIDs)
	}

	v1Bytes, err := os.ReadFile(filepath.Join(dir, SummaryV1File))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(v1Bytes), "COORD-REV-") {
		t.Fatal("summary v1 must not contain later revision coordinates")
	}
	v3Bytes, err := os.ReadFile(filepath.Join(dir, SummaryV3File))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(v3Bytes), "COORD-REV-20261208-002-BACKFILL") ||
		!strings.Contains(string(v3Bytes), "COORD-REV-20261208-003-MANUAL") {
		t.Fatal("summary v3 must reference appended revision coordinates")
	}
}

func TestRunIsDeterministic(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	if _, err := Run(first); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(second); err != nil {
		t.Fatal(err)
	}

	coreFiles := []string{
		OriginalCoordinatesFile,
		RevisionSequenceFile,
		StdlibProbeFile,
		SummaryV1File,
		SummaryV2File,
		SummaryV3File,
		ManifestFileName,
	}
	for _, relative := range coreFiles {
		firstBytes, err := os.ReadFile(filepath.Join(first, relative))
		if err != nil {
			t.Fatal(err)
		}
		secondBytes, err := os.ReadFile(filepath.Join(second, relative))
		if err != nil {
			t.Fatal(err)
		}
		if string(firstBytes) != string(secondBytes) {
			t.Fatalf("%s differs between deterministic runs", relative)
		}
	}
}

func assertDay(t *testing.T, summary *model.SummaryVersion, timezone, date string,
	count, gaps, repeats int, originalValue, revisionValue, finalValue float64) {
	t.Helper()
	for _, day := range summary.Days {
		if day.Timezone == timezone && day.BusinessDate == date {
			if day.CoordinateCount != count || day.BoundaryGapCount != gaps ||
				day.RepeatedOccurrenceCount != repeats {
				t.Fatalf("%s %s counts = %+v", timezone, date, day)
			}
			if day.OriginalValue != originalValue || day.RevisionValue != revisionValue || day.FinalValue != finalValue {
				t.Fatalf("%s %s values = original %.1f revision %.1f final %.1f",
					timezone, date, day.OriginalValue, day.RevisionValue, day.FinalValue)
			}
			return
		}
	}
	t.Fatalf("day %s %s not found in %s", timezone, date, summary.VersionID)
}

func mockZoneName() string {
	return "Mock/Coast_DST_2026"
}
