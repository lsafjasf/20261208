package fieldmap

import (
	"errors"
	"sort"
	"time"
)

// MappingStatus is the lifecycle state of one field correspondence.
type MappingStatus string

const (
	MappingPending   MappingStatus = "pending"
	MappingConfirmed MappingStatus = "confirmed"
	MappingRejected  MappingStatus = "rejected"
	MappingSeparated MappingStatus = "separated"
)

// Review is the explicit human confirmation of meaning, unit, and grain.
type Review struct {
	Reviewer  string `json:"reviewer"`
	Meaning   string `json:"meaning"`
	Unit      string `json:"unit"`
	Grain     string `json:"grain"`
	Note      string `json:"note,omitempty"`
	DecidedAt string `json:"decidedAt"`
}

// Attempt records one review decision, including failed dimension gates.
type Attempt struct {
	Action  string   `json:"action"`
	At      string   `json:"at"`
	Success bool     `json:"success"`
	Errors  []string `json:"errors,omitempty"`
	Review  *Review  `json:"review,omitempty"`
}

// Mapping is the persistent correspondence between two qualified fields.
type Mapping struct {
	ID                   string        `json:"id"`
	CandidateID          string        `json:"candidateId"`
	Kind                 string        `json:"kind"`
	Source               Ref           `json:"source"`
	Target               Ref           `json:"target"`
	Signals              []string      `json:"signals"`
	Status               MappingStatus `json:"status"`
	SourceDimensions     Dimensions    `json:"sourceDimensions"`
	TargetDimensions     Dimensions    `json:"targetDimensions"`
	DimensionDifferences []string      `json:"dimensionDifferences"`
	Review               *Review       `json:"review,omitempty"`
	Attempts             []Attempt     `json:"attempts"`
	CreatedAt            string        `json:"createdAt"`
	UpdatedAt            string        `json:"updatedAt"`
}

// MetricRoute declares which confirmed mappings supply a metric's numerator
// and denominator. The denominator destination is therefore part of the
// persistent ledger rather than being inferred from a bare field name.
type MetricRoute struct {
	MetricID              string   `json:"metricId"`
	MetricName            string   `json:"metricName"`
	CanonicalMeaning      string   `json:"canonicalMeaning"`
	Unit                  string   `json:"unit"`
	Grain                 string   `json:"grain"`
	NumeratorMappingIDs   []string `json:"numeratorMappingIds"`
	DenominatorType       string   `json:"denominatorType"`
	DenominatorMeaning    string   `json:"denominatorMeaning"`
	DenominatorMappingIDs []string `json:"denominatorMappingIds"`
	Enabled               bool     `json:"enabled"`
}

// QueryAudit records whether a downstream query was allowed or blocked.
type QueryAudit struct {
	MetricID  string   `json:"metricId"`
	At        string   `json:"at"`
	Allowed   bool     `json:"allowed"`
	Reason    string   `json:"reason"`
	Missing   []string `json:"missingMappingIds,omitempty"`
	ResultRef string   `json:"resultRef,omitempty"`
}

// Ledger is the single JSON-backed state for a field-mapping workspace.
type Ledger struct {
	Format     string        `json:"format"`
	UID        string        `json:"uid"`
	CreatedAt  string        `json:"createdAt"`
	UpdatedAt  string        `json:"updatedAt"`
	Catalog    Catalog       `json:"catalog"`
	Lexicon    Lexicon       `json:"lexicon"`
	Candidates []Candidate   `json:"candidates"`
	Mappings   []Mapping     `json:"mappings"`
	Routes     []MetricRoute `json:"metricRoutes"`
	QueryAudit []QueryAudit  `json:"queryAudit,omitempty"`
}

// ErrQueryDisabled means a downstream query lacks confirmed mappings.
var ErrQueryDisabled = errors.New("downstream query is disabled until all required mappings are confirmed")

// NewLedger creates an empty persistent ledger for the supplied mock catalog.
func NewLedger(uid string, catalog Catalog, lexicon Lexicon, now time.Time) *Ledger {
	timestamp := now.UTC().Format(time.RFC3339)
	return &Ledger{
		Format:    LedgerFormat,
		UID:       uid,
		CreatedAt: timestamp,
		UpdatedAt: timestamp,
		Catalog:   catalog,
		Lexicon:   lexicon,
	}
}

// Matcher returns a matcher bound to the ledger catalog and lexicon.
func (l *Ledger) Matcher() *Matcher {
	return NewMatcher(l.Catalog, l.Lexicon)
}

// SyncCandidates replaces generated candidates while preserving review status
// already attached to matching mapping records.
func (l *Ledger) SyncCandidates(now time.Time) {
	l.Candidates = l.Matcher().Candidates()
	statusByCandidate := make(map[string]CandidateStatus)
	for _, mapping := range l.Mappings {
		if mapping.CandidateID != "" {
			statusByCandidate[mapping.CandidateID] = CandidateStatus(mapping.Status)
		}
	}
	for i := range l.Candidates {
		if status, ok := statusByCandidate[l.Candidates[i].ID]; ok {
			l.Candidates[i].Status = status
		}
	}
	l.UpdatedAt = now.UTC().Format(time.RFC3339)
}

// CandidateByID returns a candidate by stable ID.
func (l *Ledger) CandidateByID(id string) (Candidate, bool) {
	for _, candidate := range l.Candidates {
		if candidate.ID == id {
			return candidate, true
		}
	}
	return Candidate{}, false
}

// MappingByID returns a mapping by stable ID.
func (l *Ledger) MappingByID(id string) (Mapping, bool) {
	for _, mapping := range l.Mappings {
		if mapping.ID == id {
			return mapping, true
		}
	}
	return Mapping{}, false
}

// RouteByID returns a metric route.
func (l *Ledger) RouteByID(id string) (MetricRoute, bool) {
	for _, route := range l.Routes {
		if route.MetricID == id {
			return route, true
		}
	}
	return MetricRoute{}, false
}

// AddQueryAudit appends a deterministic-order-independent audit entry.
func (l *Ledger) AddQueryAudit(audit QueryAudit, now time.Time) {
	if audit.At == "" {
		audit.At = now.UTC().Format(time.RFC3339)
	}
	l.QueryAudit = append(l.QueryAudit, audit)
	l.UpdatedAt = audit.At
}

// SortedMappings returns mappings sorted by ID for stable reports.
func (l *Ledger) SortedMappings() []Mapping {
	mappings := append([]Mapping(nil), l.Mappings...)
	sort.Slice(mappings, func(i, j int) bool { return mappings[i].ID < mappings[j].ID })
	return mappings
}
