// Package mockzone builds a deterministic IANA-compatible TZif blob for a
// local replay zone. The blob is loaded by time.LoadLocationFromTZData, so
// missing and repeated hours are interpreted by the Go standard library rather
// than by a hand-written DST table.
package mockzone

import (
	"sync"
	"time"
)

const (
	Name              = "Mock/Coast_DST_2026"
	StandardAbbr      = "LST"
	DaylightAbbr      = "LDT"
	StandardOffset    = 8 * 60 * 60
	DaylightOffset    = 9 * 60 * 60
	SpringLocalWall   = "2026-03-08T02:00:00"
	FallLocalWall     = "2026-11-01T02:00:00"
	SpringTransition  = "2026-03-07T18:00:00Z"
	FallTransition    = "2026-10-31T17:00:00Z"
	SpringMissingHour = "2026-03-08T02:00:00"
	FallRepeatedHour  = "2026-11-01T01:00:00"
)

type State struct {
	Abbreviation string
	Offset       int
	IsDST        bool
}

type Transition struct {
	ID           string
	Kind         string
	LocalWall    string
	UTCInstant   time.Time
	Before       State
	After        State
	MissingWall  string
	RepeatedWall string
}

var (
	locationOnce sync.Once
	location     *time.Location
	locationErr  error
)

func MustLocation() *time.Location {
	loc, err := Location()
	if err != nil {
		panic(err)
	}
	return loc
}

func Location() (*time.Location, error) {
	locationOnce.Do(func() {
		data, err := TZData()
		if err != nil {
			locationErr = err
			return
		}
		location, locationErr = time.LoadLocationFromTZData(Name, data)
	})
	return location, locationErr
}

func Transitions() []Transition {
	return []Transition{
		{
			ID:           "spring-forward-2026",
			Kind:         "spring_forward",
			LocalWall:    SpringLocalWall,
			UTCInstant:   mustUTC(SpringTransition),
			Before:       State{Abbreviation: StandardAbbr, Offset: StandardOffset, IsDST: false},
			After:        State{Abbreviation: DaylightAbbr, Offset: DaylightOffset, IsDST: true},
			MissingWall:  SpringMissingHour,
			RepeatedWall: "",
		},
		{
			ID:           "fall-back-2026",
			Kind:         "fall_back",
			LocalWall:    FallLocalWall,
			UTCInstant:   mustUTC(FallTransition),
			Before:       State{Abbreviation: DaylightAbbr, Offset: DaylightOffset, IsDST: true},
			After:        State{Abbreviation: StandardAbbr, Offset: StandardOffset, IsDST: false},
			MissingWall:  "",
			RepeatedWall: FallRepeatedHour,
		},
	}
}

func mustUTC(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return t
}
