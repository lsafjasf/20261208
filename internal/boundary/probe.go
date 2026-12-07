// Package boundary records how the Go standard library resolves the mock
// DST boundary walls. These observations are evidence for the coordinate
// classification; the ledger keeps the requested raw wall independently.
package boundary

import (
	"runtime"
	"time"

	"dstdayledger/internal/mockzone"
)

const LocalWallLayout = "2006-01-02T15:04:05"

type DateProbe struct {
	Label                    string `json:"label"`
	RequestedLocalWall       string `json:"requested_local_wall"`
	StdlibResultLocalWall    string `json:"stdlib_date_result_local"`
	StdlibResultUTC          string `json:"stdlib_date_result_utc"`
	UnixSeconds              int64  `json:"unix_seconds"`
	ZoneAbbreviation         string `json:"zone_abbreviation"`
	UTCOffsetSeconds         int    `json:"utc_offset_seconds"`
	ReturnedWallMatchesInput bool   `json:"returned_wall_matches_input"`
	Observation              string `json:"observation"`
}

type EdgeProbe struct {
	Label            string `json:"label"`
	UnixSeconds      int64  `json:"unix_seconds"`
	UTC              string `json:"utc"`
	Local            string `json:"local"`
	ZoneAbbreviation string `json:"zone_abbreviation"`
	UTCOffsetSeconds int    `json:"utc_offset_seconds"`
}

type Document struct {
	SchemaVersion        string      `json:"schema_version"`
	GoModuleDirective    string      `json:"go_module_directive"`
	RuntimeVersion       string      `json:"runtime_version"`
	ZoneName             string      `json:"zone_name"`
	TZifByteLength       int         `json:"tzif_byte_length"`
	DateProbes           []DateProbe `json:"date_probes"`
	TransitionEdgeProbes []EdgeProbe `json:"transition_edge_probes"`
	Interpretation       []string    `json:"interpretation"`
}

// BuildMockProbe evaluates fixed key walls with the standard time package.
func BuildMockProbe() (Document, error) {
	loc, err := mockzone.Location()
	if err != nil {
		return Document{}, err
	}
	data, err := mockzone.TZData()
	if err != nil {
		return Document{}, err
	}
	transitions := mockzone.Transitions()
	spring := transitions[0].UTCInstant
	fall := transitions[1].UTCInstant

	dateCases := []struct {
		label   string
		year    int
		month   time.Month
		day     int
		hour    int
		minute  int
		request string
		obs     string
	}{
		{"spring-missing-hour-start", 2026, time.March, 8, 2, 0, mockzone.SpringMissingHour,
			"time.Date normalizes the skipped wall to a valid Go instant; the raw requested wall remains a separate coordinate."},
		{"spring-missing-half-hour", 2026, time.March, 8, 2, 30, "2026-03-08T02:30:00",
			"The 02:30 wall is inside the nonexistent spring-forward interval and has no exact local-to-UTC pair."},
		{"spring-first-existing-hour", 2026, time.March, 8, 3, 0, "2026-03-08T03:00:00",
			"After the jump, 03:00 LDT is the first valid hour."},
		{"fall-ambiguous-hour-start", 2026, time.November, 1, 1, 0, mockzone.FallRepeatedHour,
			"time.Date selects one deterministic occurrence; the replay stores both occurrences with distinct UTC coordinates."},
		{"fall-ambiguous-half-hour", 2026, time.November, 1, 1, 30, "2026-11-01T01:30:00",
			"01:30 occurs twice; offset and Unix timestamp distinguish the two coordinates."},
		{"fall-second-existing-hour", 2026, time.November, 1, 2, 0, "2026-11-01T02:00:00",
			"After the repeated 01:00 slot, 02:00 LST is valid once."},
	}

	probes := make([]DateProbe, 0, len(dateCases))
	for _, tc := range dateCases {
		result := time.Date(tc.year, tc.month, tc.day, tc.hour, tc.minute, 0, 0, loc)
		zone, offset := result.Zone()
		probes = append(probes, DateProbe{
			Label:                    tc.label,
			RequestedLocalWall:       tc.request,
			StdlibResultLocalWall:    result.Format(LocalWallLayout),
			StdlibResultUTC:          result.UTC().Format(time.RFC3339),
			UnixSeconds:              result.Unix(),
			ZoneAbbreviation:         zone,
			UTCOffsetSeconds:         offset,
			ReturnedWallMatchesInput: result.Format(LocalWallLayout) == tc.request,
			Observation:              tc.obs,
		})
	}

	edges := make([]EdgeProbe, 0, 6)
	for _, boundary := range []struct {
		name string
		at   time.Time
	}{
		{"spring-one-second-before", spring.Add(-time.Second)},
		{"spring-transition-instant", spring},
		{"spring-one-second-after", spring.Add(time.Second)},
		{"fall-one-second-before", fall.Add(-time.Second)},
		{"fall-transition-instant", fall},
		{"fall-one-second-after", fall.Add(time.Second)},
		{"fall-repeated-hour-first-start", fall.Add(-time.Hour)},
		{"fall-repeated-hour-second-start", fall},
	} {
		edgeTime := boundary.at.In(loc)
		zone, offset := edgeTime.Zone()
		edges = append(edges, EdgeProbe{
			Label:            boundary.name,
			UnixSeconds:      boundary.at.Unix(),
			UTC:              boundary.at.UTC().Format(time.RFC3339),
			Local:            edgeTime.Format(LocalWallLayout),
			ZoneAbbreviation: zone,
			UTCOffsetSeconds: offset,
		})
	}

	return Document{
		SchemaVersion:        "dst-boundary-stdlib-probe/v1",
		GoModuleDirective:    "go 1.24",
		RuntimeVersion:       runtime.Version(),
		ZoneName:             mockzone.Name,
		TZifByteLength:       len(data),
		DateProbes:           probes,
		TransitionEdgeProbes: edges,
		Interpretation: []string{
			"Spring forward removes the 02:00 hour in the mock zone; Go's normalized Date result is evidence, not a replacement for the raw coordinate.",
			"Fall back repeats the 01:00 hour; the edge probes show LDT at the first start and LST at the second start.",
			"The ledger classifies coordinates from the replayed mock transition and preserves the requested local wall and unified UTC pair.",
		},
	}, nil
}
