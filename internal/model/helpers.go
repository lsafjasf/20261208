package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ValidKind returns true for the two archive domains this tool resolves.
func ValidKind(kind string) bool {
	return kind == "person" || kind == "place"
}

// NormalizeName produces a conservative comparison key. It does not invent
// aliases; it only removes spacing/case/width differences in the original
// name text. The original name on Record is always retained verbatim.
func NormalizeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			r = r - 0xFEE0
		case r == 0x3000:
			r = ' '
		}
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// Known reports whether a year range was supplied.
func (t TimeSpan) Known() bool {
	return t.StartYear != 0
}

// Overlaps compares inclusive year ranges. Unknown ranges never overlap.
func (t TimeSpan) Overlaps(o TimeSpan) bool {
	if !t.Known() || !o.Known() {
		return false
	}
	return t.StartYear <= o.EndYear && o.StartYear <= t.EndYear
}

// GapYears is the number of years between two non-overlapping ranges. A
// negative result means overlap. Unknown ranges return 0.
func (t TimeSpan) GapYears(o TimeSpan) int {
	if !t.Known() || !o.Known() {
		return 0
	}
	switch {
	case t.EndYear < o.StartYear:
		return o.StartYear - t.EndYear
	case o.EndYear < t.StartYear:
		return t.StartYear - o.EndYear
	default:
		return 0
	}
}

// RangeLabel is a compact display form that keeps the original wording.
func (t TimeSpan) RangeLabel() string {
	if s := strings.TrimSpace(t.Text); s != "" {
		return s
	}
	if !t.Known() {
		return "时间不详"
	}
	if t.StartYear == t.EndYear {
		return fmt.Sprintf("%d", t.StartYear)
	}
	return fmt.Sprintf("%d-%d", t.StartYear, t.EndYear)
}

// AggregateSpan returns the outer bounds of a set of records.
func AggregateSpan(records []Record) TimeSpan {
	var out TimeSpan
	for _, r := range records {
		if !r.Time.Known() {
			continue
		}
		if !out.Known() {
			out = TimeSpan{StartYear: r.Time.StartYear, EndYear: r.Time.EndYear}
			continue
		}
		if r.Time.StartYear < out.StartYear {
			out.StartYear = r.Time.StartYear
		}
		if r.Time.EndYear > out.EndYear {
			out.EndYear = r.Time.EndYear
		}
	}
	if out.Known() {
		out.Text = out.RangeLabel()
	}
	return out
}

// SortRecords orders records by archival time, then ID, deterministically.
func SortRecords(records []Record) {
	sort.SliceStable(records, func(i, j int) bool {
		a, b := records[i], records[j]
		ak, bk := a.Time.Known(), b.Time.Known()
		if ak != bk {
			return ak
		}
		if a.Time.StartYear != b.Time.StartYear {
			return a.Time.StartYear < b.Time.StartYear
		}
		if a.Time.EndYear != b.Time.EndYear {
			return a.Time.EndYear < b.Time.EndYear
		}
		return a.ID < b.ID
	})
}

// Lookup helpers keep the public JSON document in arrays while allowing
// operations to resolve references quickly.
func (s *State) SourceByID(id string) (Source, bool) {
	for _, v := range s.Sources {
		if v.ID == id {
			return v, true
		}
	}
	return Source{}, false
}

func (s *State) RecordByID(id string) (Record, bool) {
	for _, v := range s.Records {
		if v.ID == id {
			return v, true
		}
	}
	return Record{}, false
}

func (s *State) EntityByID(id string) (Entity, bool) {
	for _, v := range s.Entities {
		if v.ID == id {
			return v, true
		}
	}
	return Entity{}, false
}

func (s *State) EntityIndex(id string) int {
	for i := range s.Entities {
		if s.Entities[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *State) RecordIndex(id string) int {
	for i := range s.Records {
		if s.Records[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *State) SourceIndex(id string) int {
	for i := range s.Sources {
		if s.Sources[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *State) BatchKnown(id string) bool {
	for _, b := range s.Batches {
		if b.ID == id {
			return true
		}
	}
	return false
}

// RecordsForEntity expands an entity to exact source observations.
func (s *State) RecordsForEntity(id string) ([]Record, error) {
	e, ok := s.EntityByID(id)
	if !ok {
		return nil, fmt.Errorf("%w: entity %s", ErrNotFound, id)
	}
	out := make([]Record, 0, len(e.RecordIDs))
	for _, rid := range e.RecordIDs {
		r, ok := s.RecordByID(rid)
		if !ok {
			return nil, fmt.Errorf("entity %s references missing record %s", id, rid)
		}
		out = append(out, r)
	}
	SortRecords(out)
	return out, nil
}

var ErrNotFound = errors.New("not found")

// Now returns the canonical timestamp representation used in JSON.
func Now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func shasum(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func chainHash(prev string, payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte(prev))
	h.Write([]byte{'\n'})
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ShortHash is useful for deterministic fixture IDs and display.
func ShortHash(v any) string {
	sum, err := shasum(v)
	if err != nil {
		return "error"
	}
	return sum[:12]
}
