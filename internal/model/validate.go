package model

import (
	"errors"
	"fmt"
	"strings"
)

// NewState returns a valid empty document.
func NewState(at string) *State {
	return &State{
		Schema:    SchemaVersion,
		CreatedAt: at,
		UpdatedAt: at,
		Sources:   []Source{},
		Records:   []Record{},
		Entities:  []Entity{},
		Batches:   []Batch{},
		Revisions: []Revision{},
		Access:    []AccessEvent{},
	}
}

// EnsureState repairs only representational gaps (nil slices and missing
// schema/created timestamps). It never rewrites record content.
func EnsureState(s *State, at string) error {
	if s.Schema == "" {
		s.Schema = SchemaVersion
	}
	if s.Schema != SchemaVersion {
		return fmt.Errorf("unsupported state schema %q", s.Schema)
	}
	if s.CreatedAt == "" {
		s.CreatedAt = at
	}
	if s.UpdatedAt == "" {
		s.UpdatedAt = at
	}
	if s.Sources == nil {
		s.Sources = []Source{}
	}
	if s.Records == nil {
		s.Records = []Record{}
	}
	if s.Entities == nil {
		s.Entities = []Entity{}
	}
	if s.Batches == nil {
		s.Batches = []Batch{}
	}
	if s.Revisions == nil {
		s.Revisions = []Revision{}
	}
	if s.Access == nil {
		s.Access = []AccessEvent{}
	}
	return nil
}

func ValidateSource(src Source) error {
	if strings.TrimSpace(src.ID) == "" {
		return errors.New("source id is required")
	}
	if strings.TrimSpace(src.Archive) == "" {
		return fmt.Errorf("source %s: archive is required", src.ID)
	}
	if strings.TrimSpace(src.Citation) == "" {
		return fmt.Errorf("source %s: citation is required for traceability", src.ID)
	}
	return nil
}

func ValidateRecord(r Record, sources []Source) error {
	if strings.TrimSpace(r.ID) == "" {
		return errors.New("record id is required")
	}
	if !ValidKind(r.Kind) {
		return fmt.Errorf("record %s: kind must be person or place", r.ID)
	}
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("record %s: original name is required", r.ID)
	}
	if strings.TrimSpace(r.Context) == "" {
		return fmt.Errorf("record %s: context is required", r.ID)
	}
	if r.Time.StartYear == 0 && strings.TrimSpace(r.Time.Text) == "" {
		return fmt.Errorf("record %s: time needs a year or text label", r.ID)
	}
	if !r.Time.Known() && r.Time.EndYear != 0 {
		return fmt.Errorf("record %s: end year without a start year", r.ID)
	}
	if r.Time.Known() && r.Time.EndYear != 0 && r.Time.EndYear < r.Time.StartYear {
		return fmt.Errorf("record %s: end year precedes start year", r.ID)
	}
	var found bool
	for _, src := range sources {
		if src.ID == r.SourceID {
			found = true
			if err := ValidateSource(src); err != nil {
				return err
			}
			break
		}
	}
	if !found {
		return fmt.Errorf("record %s: source %s is not registered; untraceable links are hints, not facts", r.ID, r.SourceID)
	}
	return nil
}

func ValidateEntity(e Entity) error {
	if strings.TrimSpace(e.ID) == "" {
		return errors.New("entity id is required")
	}
	if !ValidKind(e.Kind) {
		return fmt.Errorf("entity %s: kind must be person or place", e.ID)
	}
	if len(e.RecordIDs) == 0 {
		return fmt.Errorf("entity %s: at least one record is required", e.ID)
	}
	switch e.Status {
	case StatusActive, StatusMerged, StatusSplit:
	default:
		return fmt.Errorf("entity %s: unknown status %q", e.ID, e.Status)
	}
	switch e.Origin {
	case "record", "merge", "split":
	default:
		return fmt.Errorf("entity %s: unknown origin %q", e.ID, e.Origin)
	}
	return nil
}
