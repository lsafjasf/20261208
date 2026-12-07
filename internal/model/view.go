package model

import "fmt"

// MemberView expands an entity member to its exact original name and source.
type MemberView struct {
	RecordID  string   `json:"recordId"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Context   string   `json:"context"`
	Place     string   `json:"place,omitempty"`
	Time      TimeSpan `json:"time"`
	SourceID  string   `json:"sourceId"`
	Source    Source   `json:"source"`
	Traceable bool     `json:"traceable"`
	EntityIDs []string `json:"entityIds"`
}

// TimelineEntry is one record interval in an expanded timeline. It is never
// synthesized; every entry points back to one source observation.
type TimelineEntry struct {
	RecordID string   `json:"recordId"`
	Name     string   `json:"name"`
	Context  string   `json:"context"`
	Time     TimeSpan `json:"time"`
	SourceID string   `json:"sourceId"`
}

type EntityView struct {
	Entity   Entity          `json:"entity"`
	Members  []MemberView    `json:"members"`
	Timeline []TimelineEntry `json:"timeline"`
	Span     TimeSpan        `json:"span"`
}

func (s *State) ExpandEntity(id string) (EntityView, error) {
	e, ok := s.EntityByID(id)
	if !ok {
		return EntityView{}, fmt.Errorf("%w: entity %s", ErrNotFound, id)
	}
	records, err := s.RecordsForEntity(id)
	if err != nil {
		return EntityView{}, err
	}
	view := EntityView{Entity: e, Span: AggregateSpan(records)}
	for _, r := range records {
		src, ok := s.SourceByID(r.SourceID)
		traceable := ok && src.Citation != ""
		mv := MemberView{
			RecordID:  r.ID,
			Kind:      r.Kind,
			Name:      r.Name,
			Context:   r.Context,
			Place:     r.Place,
			Time:      r.Time,
			SourceID:  r.SourceID,
			Source:    src,
			Traceable: traceable,
			EntityIDs: s.EntitiesForRecord(r.ID),
		}
		view.Members = append(view.Members, mv)
		view.Timeline = append(view.Timeline, TimelineEntry{
			RecordID: r.ID,
			Name:     r.Name,
			Context:  r.Context,
			Time:     r.Time,
			SourceID: r.SourceID,
		})
	}
	return view, nil
}

// EntitiesForRecord lists every entity node that still contains the record,
// including historical merged/split nodes. Active membership is unambiguous.
func (s *State) EntitiesForRecord(recordID string) []string {
	out := []string{}
	for _, e := range s.Entities {
		for _, rid := range e.RecordIDs {
			if rid == recordID {
				out = append(out, e.ID)
				break
			}
		}
	}
	return out
}
