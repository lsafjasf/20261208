// Package model defines the immutable coordinates, append-only revisions,
// and versioned business summaries used by the DST day-boundary ledger.
package model

const SchemaVersion = "dst-day-ledger/v1"

// Boundary classifications are derived from the replayed mock zone.
const (
	BoundaryNormal         = "normal"
	BoundarySpringGap      = "spring_forward_missing_hour"
	BoundaryFallRepeat     = "fall_back_repeated_hour"
	BoundaryCalendarSwitch = "calendar_timezone_switch"
)

// Record kinds distinguish the frozen replay stream from appended revisions.
const (
	RecordKindOriginal       = "original_hour_coordinate"
	RecordKindBackfill       = "appended_backfill_coordinate"
	RecordKindManualAddition = "manual_coordinate_addition"
)

// Resolution describes how a raw local wall coordinate maps to UTC.
const (
	ResolutionExact            = "exact_local_to_utc"
	ResolutionMissingAnchor    = "missing_hour_uses_transition_anchor"
	ResolutionRepeatFirst      = "repeated_hour_first_occurrence"
	ResolutionRepeatSecond     = "repeated_hour_second_occurrence"
	ResolutionAppendedBackfill = "appended_backfill_coordinate"
	ResolutionManualAddition   = "manual_coordinate_addition"
)

// Coordinate is one preserved pair of regional local time and unified UTC.
// Original coordinates are never updated after the replay document is written.
type Coordinate struct {
	ID                       string  `json:"id"`
	Sequence                 int     `json:"sequence"`
	RecordKind               string  `json:"record_kind"`
	BusinessDate             string  `json:"business_date"`
	OriginalLocalTime        string  `json:"original_local_time"`
	OriginalLocalLayout      string  `json:"original_local_layout"`
	RegionTimezone           string  `json:"region_timezone"`
	OriginalOffsetSeconds    int     `json:"original_offset_seconds"`
	OriginalZoneAbbreviation string  `json:"original_zone_abbreviation"`
	UnifiedTime              string  `json:"unified_time"`
	UnifiedTimeLayout        string  `json:"unified_time_layout"`
	UnixSeconds              int64   `json:"unix_seconds"`
	UnifiedOffsetSeconds     int     `json:"unified_offset_seconds"`
	UnifiedZoneAbbreviation  string  `json:"unified_zone_abbreviation"`
	BoundaryKind             string  `json:"boundary_kind"`
	Occurrence               int     `json:"occurrence"`
	Exists                   bool    `json:"exists"`
	Resolution               string  `json:"resolution"`
	LocalHour                int     `json:"local_hour"`
	Value                    float64 `json:"value"`
	IncludedInSummary        bool    `json:"included_in_summary"`
	Source                   string  `json:"source"`
	Note                     string  `json:"note,omitempty"`
	CreatedAt                string  `json:"created_at,omitempty"`
	RevisionID               string  `json:"revision_id,omitempty"`
}

// CoordinateDocument is the separate original-coordinate JSON artifact.
type CoordinateDocument struct {
	SchemaVersion    string       `json:"schema_version"`
	GeneratedAt      string       `json:"generated_at"`
	GoModuleVersion  string       `json:"go_module_version"`
	RuntimeVersion   string       `json:"runtime_version"`
	MockZone         MockZoneInfo `json:"mock_zone"`
	BusinessCalendar CalendarRef  `json:"business_calendar"`
	CoordinateCount  int          `json:"coordinate_count"`
	Coordinates      []Coordinate `json:"coordinates"`
}

type MockZoneInfo struct {
	Name             string `json:"name"`
	Source           string `json:"source"`
	StandardOffset   int    `json:"standard_offset_seconds"`
	DaylightOffset   int    `json:"daylight_offset_seconds"`
	SpringTransition string `json:"spring_transition_utc"`
	FallTransition   string `json:"fall_transition_utc"`
}

type CalendarRef struct {
	CalendarID        string `json:"calendar_id"`
	Timezone          string `json:"timezone"`
	CanonicalTimezone string `json:"canonical_timezone"`
	DayKeyLayout      string `json:"day_key_layout"`
}

// Revision is one append-only event in the revision sequence.
type Revision struct {
	Sequence              int         `json:"sequence"`
	RevisionID            string      `json:"revision_id"`
	Kind                  string      `json:"kind"`
	CreatedAt             string      `json:"created_at"`
	Author                string      `json:"author,omitempty"`
	TargetCoordinateID    string      `json:"target_coordinate_id,omitempty"`
	Reason                string      `json:"reason"`
	CoordinatesRewritten  bool        `json:"coordinates_rewritten"`
	FromTimezone          string      `json:"from_timezone,omitempty"`
	ToTimezone            string      `json:"to_timezone,omitempty"`
	CreatesSummaryVersion string      `json:"creates_summary_version,omitempty"`
	Delta                 float64     `json:"delta,omitempty"`
	NewCoordinate         *Coordinate `json:"new_coordinate,omitempty"`
}

// RevisionDocument is the separate append-only revision JSON artifact.
type RevisionDocument struct {
	SchemaVersion string     `json:"schema_version"`
	GeneratedAt   string     `json:"generated_at"`
	SequenceCount int        `json:"sequence_count"`
	Revisions     []Revision `json:"revisions"`
}

type HourTotal struct {
	LocalHour     string   `json:"local_hour"`
	Occurrence    int      `json:"occurrence"`
	CoordinateIDs []string `json:"coordinate_ids"`
	Count         int      `json:"count"`
	Value         float64  `json:"value"`
}

type DayTotal struct {
	CalendarID              string      `json:"calendar_id"`
	Timezone                string      `json:"timezone"`
	BusinessDate            string      `json:"business_date"`
	CoordinateCount         int         `json:"coordinate_count"`
	BoundaryGapCount        int         `json:"boundary_gap_count"`
	RepeatedOccurrenceCount int         `json:"repeated_occurrence_count"`
	OriginalValue           float64     `json:"original_value"`
	RevisionValue           float64     `json:"revision_value"`
	FinalValue              float64     `json:"final_value"`
	Hours                   []HourTotal `json:"hours"`
}

type SummaryVersion struct {
	SchemaVersion           string      `json:"schema_version"`
	Version                 int         `json:"version"`
	VersionID               string      `json:"version_id"`
	Trigger                 string      `json:"trigger"`
	CreatedAt               string      `json:"created_at"`
	Immutable               bool        `json:"immutable"`
	Calendar                CalendarRef `json:"calendar"`
	BasedOnVersionID        string      `json:"based_on_version_id,omitempty"`
	SourceCoordinateFile    string      `json:"source_coordinate_file"`
	RevisionSequenceFile    string      `json:"revision_sequence_file,omitempty"`
	AppliedRevisionIDs      []string    `json:"applied_revision_ids,omitempty"`
	CoordinateIDsReferenced []string    `json:"coordinate_ids_referenced"`
	Days                    []DayTotal  `json:"days"`
	Notes                   []string    `json:"notes"`
}
