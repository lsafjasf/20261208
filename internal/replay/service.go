package replay

import (
	"fmt"
	"path/filepath"
	"time"

	"dstdayledger/internal/boundary"
	"dstdayledger/internal/ledger"
	"dstdayledger/internal/mockzone"
	"dstdayledger/internal/model"
)

const (
	OriginalCoordinatesFile = "original-coordinates.json"
	RevisionSequenceFile    = "revision-sequence.json"
	StdlibProbeFile         = "boundary-stdlib-probe.json"
	SummaryV1File           = "summaries/summary-v1-regional-mock.json"
	SummaryV2File           = "summaries/summary-v2-asia-shanghai-switch.json"
	SummaryV3File           = "summaries/summary-v3-revised-regional-mock.json"
	ManifestFileName        = "manifest.json"
)

type Result struct {
	OutDir    string
	Files     []string
	Original  model.CoordinateDocument
	Revisions model.RevisionDocument
	Probe     boundary.Document
	SummaryV1 *model.SummaryVersion
	SummaryV2 *model.SummaryVersion
	SummaryV3 *model.SummaryVersion
}

// Run executes the deterministic local-mock replay and writes all JSON
// artifacts. The three summaries are separate immutable version documents.
func Run(outDir string) (*Result, error) {
	if err := ledger.EnsureDir(filepath.Join(outDir, "summaries")); err != nil {
		return nil, err
	}

	generatedAt := FixedReplayTime()
	original := BuildOriginalCoordinates(generatedAt)
	revisions := BuildRevisionSequence(generatedAt)
	probe, err := boundary.BuildMockProbe()
	if err != nil {
		return nil, fmt.Errorf("build stdlib probe: %w", err)
	}

	mockLocation := mockzone.MustLocation()
	shanghaiLocation, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		shanghaiLocation = time.FixedZone("Asia/Shanghai", 8*60*60)
	}

	mockCalendar := model.CalendarRef{
		CalendarID:        "regional-mock-dst",
		Timezone:          mockzone.Name,
		CanonicalTimezone: "UTC",
		DayKeyLayout:      "2006-01-02",
	}
	shanghaiCalendar := model.CalendarRef{
		CalendarID:        "business-calendar-asia-shanghai",
		Timezone:          "Asia/Shanghai",
		CanonicalTimezone: "UTC",
		DayKeyLayout:      "2006-01-02",
	}

	summaryV1, err := ledger.BuildSummary(
		1,
		"initial_dst_boundary_replay",
		generatedAt,
		ledger.CalendarView{Ref: mockCalendar, Location: mockLocation},
		original.Coordinates,
		nil,
		OriginalCoordinatesFile,
		"",
		"",
		[]string{
			"Frozen original regional business calendar uses the generated Mock/Coast_DST_2026 zone.",
			"The skipped spring 02:00 wall is preserved as a gap coordinate but excluded from totals.",
			"The repeated fall 01:00 wall is stored as two coordinates with occurrence ordinals 1 and 2.",
		},
	)
	if err != nil {
		return nil, err
	}

	summaryV2, err := ledger.BuildSummary(
		2,
		"timezone_switch_to_asia_shanghai",
		generatedAt.Add(time.Minute),
		ledger.CalendarView{Ref: shanghaiCalendar, Location: shanghaiLocation},
		original.Coordinates,
		nil,
		OriginalCoordinatesFile,
		RevisionSequenceFile,
		"summary-v1",
		[]string{
			"Same immutable UTC coordinates are regrouped under Asia/Shanghai; summary-v1 is not rewritten.",
			"The fall day's 00:00 LDT coordinate maps to 2026-10-31 23:00 CST and belongs to the previous Shanghai business day.",
			"REV-20261208-001 records the calendar switch as lineage, not as a mutation of historical rows.",
		},
	)
	if err != nil {
		return nil, err
	}

	effectiveCoordinates := append([]model.Coordinate(nil), original.Coordinates...)
	for _, revision := range revisions.Revisions {
		if revision.NewCoordinate != nil {
			effectiveCoordinates = append(effectiveCoordinates, *revision.NewCoordinate)
		}
	}

	summaryV3, err := ledger.BuildSummary(
		3,
		"append_only_backfill_and_manual_revision",
		generatedAt.Add(2*time.Minute),
		ledger.CalendarView{Ref: mockCalendar, Location: mockLocation},
		effectiveCoordinates,
		revisions.Revisions,
		OriginalCoordinatesFile,
		RevisionSequenceFile,
		"summary-v1",
		[]string{
			"New backfill and manual reconciliation coordinates are appended through revision-sequence.json.",
			"original-coordinates.json and summary-v1 remain byte-level logical predecessors; no old boundary row is rewritten.",
			"REV-20261208-002 adds 13.0 and REV-20261208-003 adds 7.0 as new records.",
		},
	)
	if err != nil {
		return nil, err
	}

	files := []string{
		filepath.Join(outDir, OriginalCoordinatesFile),
		filepath.Join(outDir, RevisionSequenceFile),
		filepath.Join(outDir, StdlibProbeFile),
		filepath.Join(outDir, SummaryV1File),
		filepath.Join(outDir, SummaryV2File),
		filepath.Join(outDir, SummaryV3File),
	}
	documents := []struct {
		path  string
		value any
	}{
		{files[0], original},
		{files[1], revisions},
		{files[2], probe},
		{files[3], summaryV1},
		{files[4], summaryV2},
		{files[5], summaryV3},
	}
	for _, document := range documents {
		if err := ledger.WriteJSON(document.path, document.value); err != nil {
			return nil, err
		}
	}

	manifest := buildManifest(generatedAt, outDir, files, original, revisions, summaryV1, summaryV2, summaryV3)
	manifestPath := filepath.Join(outDir, ManifestFileName)
	if err := ledger.WriteJSON(manifestPath, manifest); err != nil {
		return nil, err
	}
	files = append(files, manifestPath)

	return &Result{
		OutDir:    outDir,
		Files:     files,
		Original:  original,
		Revisions: revisions,
		Probe:     probe,
		SummaryV1: summaryV1,
		SummaryV2: summaryV2,
		SummaryV3: summaryV3,
	}, nil
}
