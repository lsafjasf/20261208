package replay

import (
	"time"

	"dstdayledger/internal/mockzone"
	"dstdayledger/internal/model"
)

const (
	RevisionTimezoneSwitch = "timezone_switch"
	RevisionBackfill       = "backfill_coordinate"
	RevisionManualAddition = "manual_coordinate_addition"
)

// BuildRevisionSequence returns the append-only sequence for the replay. The
// timezone switch is lineage only; the two data revisions add new coordinates
// and never edit the original coordinate document.
func BuildRevisionSequence(generatedAt time.Time) model.RevisionDocument {
	created := generatedAt.UTC().Format(time.RFC3339)
	backfill := appendedCoordinate(
		50,
		"COORD-REV-20261208-002-BACKFILL",
		"REV-20261208-002",
		"2026-11-01T01:20:00",
		time.Date(2026, 10, 31, 17, 20, 0, 0, time.UTC),
		2,
		13,
		"Late replay batch for the second occurrence of the repeated 01:00 hour.",
		created,
	)
	manual := appendedCoordinate(
		51,
		"COORD-REV-20261208-003-MANUAL",
		"REV-20261208-003",
		"2026-11-01T01:40:00",
		time.Date(2026, 10, 31, 17, 40, 0, 0, time.UTC),
		2,
		7,
		"Manual reconciliation entry added as a new coordinate; the old boundary row stays unchanged.",
		created,
	)
	manual.RecordKind = model.RecordKindManualAddition
	manual.Resolution = model.ResolutionManualAddition
	manual.Source = "append-only-manual-revision"

	revisions := []model.Revision{
		{
			Sequence:              1,
			RevisionID:            "REV-20261208-001",
			Kind:                  RevisionTimezoneSwitch,
			CreatedAt:             created,
			Author:                "business-calendar-admin",
			Reason:                "Unify the reporting calendar with Asia/Shanghai after the regional DST calendar is frozen; recompute a new summary instead of rewriting v1.",
			CoordinatesRewritten:  false,
			FromTimezone:          mockzone.Name,
			ToTimezone:            "Asia/Shanghai",
			CreatesSummaryVersion: "summary-v2-shanghai-switch",
		},
		{
			Sequence:              2,
			RevisionID:            "REV-20261208-002",
			Kind:                  RevisionBackfill,
			CreatedAt:             created,
			Author:                "data-backfill",
			TargetCoordinateID:    "ORIG-FALL-20261101-H01-OCC2",
			Reason:                "Backfill the late 01:20 fact belonging to the second fall-back occurrence.",
			CoordinatesRewritten:  false,
			CreatesSummaryVersion: "summary-v3-revised-region",
			NewCoordinate:         &backfill,
		},
		{
			Sequence:              3,
			RevisionID:            "REV-20261208-003",
			Kind:                  RevisionManualAddition,
			CreatedAt:             created,
			Author:                "ops.reviewer@example",
			TargetCoordinateID:    "ORIG-FALL-20261101-H01-OCC2",
			Reason:                "Manual DST-hour reconciliation: append the reviewed 01:40 adjustment as a new record.",
			CoordinatesRewritten:  false,
			CreatesSummaryVersion: "summary-v3-revised-region",
			NewCoordinate:         &manual,
		},
	}

	return model.RevisionDocument{
		SchemaVersion: model.SchemaVersion,
		GeneratedAt:   created,
		SequenceCount: len(revisions),
		Revisions:     revisions,
	}
}

func appendedCoordinate(sequence int, id, revisionID, originalLocal string, unified time.Time,
	occurrence int, value float64, note, createdAt string) model.Coordinate {
	loc := mockzone.MustLocation()
	inZone := unified.In(loc)
	zoneAbbreviation, offset := inZone.Zone()
	return model.Coordinate{
		ID:                       id,
		Sequence:                 sequence,
		RecordKind:               "appended_backfill_coordinate",
		BusinessDate:             "2026-11-01",
		OriginalLocalTime:        originalLocal,
		OriginalLocalLayout:      LocalWallLayout,
		RegionTimezone:           mockzone.Name,
		OriginalOffsetSeconds:    offset,
		OriginalZoneAbbreviation: zoneAbbreviation,
		UnifiedTime:              unified.UTC().Format(time.RFC3339),
		UnifiedTimeLayout:        time.RFC3339,
		UnixSeconds:              unified.Unix(),
		UnifiedOffsetSeconds:     offset,
		UnifiedZoneAbbreviation:  zoneAbbreviation,
		BoundaryKind:             model.BoundaryFallRepeat,
		Occurrence:               occurrence,
		Exists:                   true,
		Resolution:               model.ResolutionAppendedBackfill,
		LocalHour:                1,
		Value:                    value,
		IncludedInSummary:        true,
		Source:                   "append-only-revision-sequence",
		Note:                     note,
		CreatedAt:                createdAt,
		RevisionID:               revisionID,
	}
}
