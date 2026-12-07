package recon

import "fmt"

// IngestResult describes how an incoming report was stored.
type IngestResult struct {
	Stored Report `json:"stored"`
	Note   string `json:"note"`
}

// Ingest stores a report. Once a version of the same report ID has
// been published, any later data for it becomes a supplemental
// version appended alongside the original; the published content is
// never silently overwritten.
func Ingest(s *Store, r Report) (IngestResult, error) {
	if r.ID == "" || r.Metric == "" {
		return IngestResult{}, fmt.Errorf("report id and metric are required")
	}
	latest, published := s.LatestVersion(r.ID)
	if !published {
		if r.Kind == "" {
			r.Kind = KindPublished
		}
		if r.Version == 0 {
			r.Version = 1
		}
		s.Append(r)
		return IngestResult{Stored: r, Note: "published initial version"}, nil
	}
	if r.Kind == KindPublished {
		return IngestResult{}, fmt.Errorf(
			"report %s already published at version %d: late data must arrive as a supplemental version",
			r.ID, latest.Version)
	}
	r.Kind = KindSupplemental
	r.Version = latest.Version + 1
	s.Append(r)
	return IngestResult{
		Stored: r,
		Note:   fmt.Sprintf("late data stored as supplemental version %d; published version %d untouched", r.Version, latest.Version),
	}, nil
}
