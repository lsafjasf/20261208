// Package replay builds the deterministic local-mock boundary fixture and
// turns it into preserved original-local/UTC coordinate pairs.
package replay

import (
	"runtime"
	"strconv"
	"time"

	"dstdayledger/internal/mockzone"
	"dstdayledger/internal/model"
)

const LocalWallLayout = "2006-01-02T15:04:05"

// FixedReplayTime keeps the demo and generated JSON byte-for-byte reproducible.
func FixedReplayTime() time.Time {
	return time.Date(2026, 12, 8, 9, 0, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60))
}

// BuildOriginalCoordinates replays the two DST boundary days in the mock zone.
// It creates one row for every nominal hour, plus an extra row for the repeated
// fall-back hour and a gap marker for the skipped spring-forward hour.
func BuildOriginalCoordinates(generatedAt time.Time) model.CoordinateDocument {
	loc := mockzone.MustLocation()
	spring := mockzone.Transitions()[0]
	fall := mockzone.Transitions()[1]
	coordinates := make([]model.Coordinate, 0, 49)
	sequence := 0

	add := func(spec coordinateSpec) {
		sequence++
		inZone := spec.UnifiedTime.In(loc)
		zoneAbbreviation, zoneOffset := inZone.Zone()
		coordinates = append(coordinates, model.Coordinate{
			ID:                       spec.ID,
			Sequence:                 sequence,
			RecordKind:               model.RecordKindOriginal,
			BusinessDate:             spec.BusinessDate,
			OriginalLocalTime:        spec.OriginalLocal,
			OriginalLocalLayout:      LocalWallLayout,
			RegionTimezone:           mockzone.Name,
			OriginalOffsetSeconds:    spec.OriginalOffset,
			OriginalZoneAbbreviation: spec.OriginalAbbr,
			UnifiedTime:              spec.UnifiedTime.UTC().Format(time.RFC3339),
			UnifiedTimeLayout:        time.RFC3339,
			UnixSeconds:              spec.UnifiedTime.Unix(),
			UnifiedOffsetSeconds:     zoneOffset,
			UnifiedZoneAbbreviation:  zoneAbbreviation,
			BoundaryKind:             spec.BoundaryKind,
			Occurrence:               spec.Occurrence,
			Exists:                   spec.Exists,
			Resolution:               spec.Resolution,
			LocalHour:                spec.Hour,
			Value:                    spec.Value,
			IncludedInSummary:        spec.Included,
			Source:                   "local-mock-dst-replay",
			Note:                     spec.Note,
			CreatedAt:                generatedAt.UTC().Format(time.RFC3339),
		})
	}

	for hour := 0; hour < 24; hour++ {
		if hour < 2 {
			add(hourSpec("SPR", "2026-03-08", hour, 1, mockzone.StandardOffset,
				time.Date(2026, 3, 8, hour, 0, 0, 0, fixedOffset(mockzone.StandardOffset)).UTC(),
				model.BoundaryNormal, model.ResolutionExact, hourValue(hour, 1), true,
				"Spring boundary day: hour occurs before the forward jump."))
		} else if hour == 2 {
			add(coordinateSpec{
				ID:             "ORIG-SPR-20260308-H02-GAP",
				BusinessDate:   "2026-03-08",
				OriginalLocal:  mockzone.SpringMissingHour,
				UnifiedTime:    spring.UTCInstant,
				BoundaryKind:   model.BoundarySpringGap,
				Occurrence:     0,
				Exists:         false,
				Resolution:     model.ResolutionMissingAnchor,
				Hour:           hour,
				Value:          0,
				Included:       false,
				OriginalOffset: spring.Before.Offset,
				OriginalAbbr:   spring.Before.Abbreviation,
				Note:           "02:00 LST is skipped when clocks jump to 03:00 LDT; unified value is the transition anchor.",
			})
		} else {
			add(hourSpec("SPR", "2026-03-08", hour, 1, mockzone.DaylightOffset,
				time.Date(2026, 3, 8, hour, 0, 0, 0, fixedOffset(mockzone.DaylightOffset)).UTC(),
				model.BoundaryNormal, model.ResolutionExact, hourValue(hour, 1), true,
				"Spring boundary day: hour occurs after the forward jump in LDT."))
		}
	}

	for hour := 0; hour < 24; hour++ {
		if hour == 0 {
			add(hourSpec("FALL", "2026-11-01", hour, 1, mockzone.DaylightOffset,
				time.Date(2026, 11, 1, hour, 0, 0, 0, fixedOffset(mockzone.DaylightOffset)).UTC(),
				model.BoundaryNormal, model.ResolutionExact, hourValue(hour, 1), true,
				"Fall boundary day: midnight still uses LDT before the backward jump."))
			continue
		}
		if hour == 1 {
			add(hourSpec("FALL", "2026-11-01", hour, 1, mockzone.DaylightOffset,
				time.Date(2026, 11, 1, hour, 0, 0, 0, fixedOffset(mockzone.DaylightOffset)).UTC(),
				model.BoundaryFallRepeat, model.ResolutionRepeatFirst, hourValue(hour, 1), true,
				"Repeated wall hour 01:00: first occurrence is still LDT (+09:00)."))
			add(hourSpec("FALL", "2026-11-01", hour, 2, mockzone.StandardOffset,
				fall.UTCInstant,
				model.BoundaryFallRepeat, model.ResolutionRepeatSecond, hourValue(hour, 2), true,
				"Repeated wall hour 01:00: second occurrence is LST (+08:00) at the fall transition anchor."))
			continue
		}
		add(hourSpec("FALL", "2026-11-01", hour, 1, mockzone.StandardOffset,
			time.Date(2026, 11, 1, hour, 0, 0, 0, fixedOffset(mockzone.StandardOffset)).UTC(),
			model.BoundaryNormal, model.ResolutionExact, hourValue(hour, 1), true,
			"Fall boundary day: hour after the repeated 01:00 slot uses LST."))
	}

	return model.CoordinateDocument{
		SchemaVersion:   model.SchemaVersion,
		GeneratedAt:     generatedAt.UTC().Format(time.RFC3339),
		GoModuleVersion: "1.24",
		RuntimeVersion:  runtime.Version(),
		MockZone: model.MockZoneInfo{
			Name:             mockzone.Name,
			Source:           "generated minimal TZif loaded via time.LoadLocationFromTZData",
			StandardOffset:   mockzone.StandardOffset,
			DaylightOffset:   mockzone.DaylightOffset,
			SpringTransition: mockzone.SpringTransition,
			FallTransition:   mockzone.FallTransition,
		},
		BusinessCalendar: model.CalendarRef{
			CalendarID:        "regional-mock-dst",
			Timezone:          mockzone.Name,
			CanonicalTimezone: "UTC",
			DayKeyLayout:      "2006-01-02",
		},
		CoordinateCount: len(coordinates),
		Coordinates:     coordinates,
	}
}

type coordinateSpec struct {
	ID             string
	BusinessDate   string
	OriginalLocal  string
	UnifiedTime    time.Time
	BoundaryKind   string
	Occurrence     int
	Exists         bool
	Resolution     string
	Hour           int
	Value          float64
	Included       bool
	OriginalOffset int
	OriginalAbbr   string
	Note           string
}

func hourSpec(prefix, date string, hour, occurrence, offsetSeconds int, utc time.Time,
	boundaryKind, resolution string, value float64, included bool, note string) coordinateSpec {
	return coordinateSpec{
		ID:             coordinateID(prefix, date, hour, occurrence),
		BusinessDate:   date,
		OriginalLocal:  date + "T" + formatHour(hour) + ":00:00",
		UnifiedTime:    utc,
		BoundaryKind:   boundaryKind,
		Occurrence:     occurrence,
		Exists:         true,
		Resolution:     resolution,
		Hour:           hour,
		Value:          value,
		Included:       included,
		OriginalOffset: offsetSeconds,
		OriginalAbbr:   abbreviationForOffset(offsetSeconds),
		Note:           note,
	}
}

func abbreviationForOffset(offsetSeconds int) string {
	switch offsetSeconds {
	case mockzone.StandardOffset:
		return mockzone.StandardAbbr
	case mockzone.DaylightOffset:
		return mockzone.DaylightAbbr
	default:
		return "UTC"
	}
}

func coordinateID(prefix, date string, hour, occurrence int) string {
	compactDate := date[:4] + date[5:7] + date[8:10]
	if occurrence <= 1 {
		return "ORIG-" + prefix + "-" + compactDate + "-H" + formatHour(hour)
	}
	return "ORIG-" + prefix + "-" + compactDate + "-H" + formatHour(hour) + "-OCC" + strconv.Itoa(occurrence)
}

func formatHour(hour int) string {
	if hour < 10 {
		return "0" + strconv.Itoa(hour)
	}
	return strconv.Itoa(hour)
}

func hourValue(hour, occurrence int) float64 {
	return float64(100 + hour*10 + occurrence*2)
}

func fixedOffset(offsetSeconds int) *time.Location {
	return time.FixedZone("replay-offset", offsetSeconds)
}
