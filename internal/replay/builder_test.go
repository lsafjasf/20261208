package replay

import (
	"testing"
	"time"

	"dstdayledger/internal/mockzone"
	"dstdayledger/internal/model"
)

func TestBuildOriginalCoordinatesPreservesTwoCoordinates(t *testing.T) {
	document := BuildOriginalCoordinates(FixedReplayTime())
	if document.CoordinateCount != 49 || len(document.Coordinates) != 49 {
		t.Fatalf("coordinate count = %d/%d, want 49", document.CoordinateCount, len(document.Coordinates))
	}

	coordinates := make(map[string]model.Coordinate, len(document.Coordinates))
	for _, coordinate := range document.Coordinates {
		coordinates[coordinate.ID] = coordinate
	}

	gap, ok := coordinates["ORIG-SPR-20260308-H02-GAP"]
	if !ok {
		t.Fatal("missing spring gap coordinate")
	}
	if gap.Exists || gap.IncludedInSummary {
		t.Fatal("spring gap must be marked nonexistent and excluded from totals")
	}
	if gap.OriginalLocalTime != "2026-03-08T02:00:00" || gap.UnifiedTime != "2026-03-07T18:00:00Z" {
		t.Fatalf("gap coordinates = %s / %s", gap.OriginalLocalTime, gap.UnifiedTime)
	}
	if gap.OriginalOffsetSeconds != mockzone.StandardOffset || gap.OriginalZoneAbbreviation != mockzone.StandardAbbr {
		t.Fatalf("gap original zone = %s/%d", gap.OriginalZoneAbbreviation, gap.OriginalOffsetSeconds)
	}
	if gap.UnifiedOffsetSeconds != mockzone.DaylightOffset || gap.UnifiedZoneAbbreviation != mockzone.DaylightAbbr {
		t.Fatalf("gap unified zone = %s/%d", gap.UnifiedZoneAbbreviation, gap.UnifiedOffsetSeconds)
	}

	first, ok := coordinates["ORIG-FALL-20261101-H01"]
	if !ok {
		t.Fatal("missing first fall occurrence")
	}
	second, ok := coordinates["ORIG-FALL-20261101-H01-OCC2"]
	if !ok {
		t.Fatal("missing second fall occurrence")
	}
	if first.OriginalLocalTime != second.OriginalLocalTime || first.OriginalLocalTime != "2026-11-01T01:00:00" {
		t.Fatal("repeated occurrences must preserve identical raw local wall")
	}
	if first.UnifiedTime != "2026-10-31T16:00:00Z" || first.UnifiedZoneAbbreviation != mockzone.DaylightAbbr {
		t.Fatalf("first occurrence = %s %s/%d", first.UnifiedTime, first.UnifiedZoneAbbreviation, first.UnifiedOffsetSeconds)
	}
	if second.UnifiedTime != "2026-10-31T17:00:00Z" || second.UnifiedZoneAbbreviation != mockzone.StandardAbbr {
		t.Fatalf("second occurrence = %s %s/%d", second.UnifiedTime, second.UnifiedZoneAbbreviation, second.UnifiedOffsetSeconds)
	}
	if first.UnixSeconds == second.UnixSeconds {
		t.Fatal("repeated occurrences must have distinct unified coordinates")
	}

	loc := mockzone.MustLocation()
	duplicateWalls := 0
	for _, coordinate := range document.Coordinates {
		if coordinate.OriginalLocalTime == "2026-11-01T01:00:00" {
			duplicateWalls++
		}
		if !coordinate.IncludedInSummary {
			continue
		}
		unified, err := time.Parse(time.RFC3339, coordinate.UnifiedTime)
		if err != nil {
			t.Fatalf("parse %s: %v", coordinate.ID, err)
		}
		if got := unified.In(loc).Format(LocalWallLayout); got != coordinate.OriginalLocalTime {
			t.Fatalf("%s round trip = %s, want raw %s", coordinate.ID, got, coordinate.OriginalLocalTime)
		}
	}
	if duplicateWalls != 2 {
		t.Fatalf("duplicate 01:00 rows = %d, want 2", duplicateWalls)
	}
}
