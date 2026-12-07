package domain

import "time"

type Workspace struct {
	SchemaVersion int               `json:"schema_version"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
	Members       []Member          `json:"members"`
	Tasks         []Task            `json:"tasks"`
	Activities    []Activity        `json:"activities"`
	Outputs       []OutputEvidence  `json:"outputs"`
	Graph         ContributionGraph `json:"graph"`
	Appeals       []Appeal          `json:"appeals"`
	Adjudications []Adjudication    `json:"adjudications"`
	Audits        []AuditEntry      `json:"audits"`
}

type ContributionGraph struct {
	CompiledAt time.Time            `json:"compiled_at"`
	Tasks      map[string]TaskGraph `json:"tasks"`
}

type TaskGraph struct {
	TaskID         string               `json:"task_id"`
	Revision       int                  `json:"revision"`
	RecalculatedAt time.Time            `json:"recalculated_at"`
	Reason         string               `json:"reason"`
	Nodes          []GraphNode          `json:"nodes"`
	Edges          []GraphEdge          `json:"edges"`
	Contributions  []MemberContribution `json:"contributions"`
}

type GraphNode struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	RefID  string            `json:"ref_id"`
	Label  string            `json:"label"`
	Fields map[string]string `json:"fields,omitempty"`
}

type GraphEdge struct {
	ID         string `json:"id"`
	From       string `json:"from"`
	To         string `json:"to"`
	Kind       string `json:"kind"`
	ActivityID string `json:"activity_id,omitempty"`
	EvidenceID string `json:"evidence_id,omitempty"`
	Source     string `json:"source,omitempty"`
}

type MemberContribution struct {
	MemberID        string                 `json:"member_id"`
	MemberName      string                 `json:"member_name"`
	Departed        bool                   `json:"departed"`
	VisibleActivity ActivitySummary        `json:"visible_activity"`
	ActualOutput    OutputSummary          `json:"actual_output"`
	Evidence        []ContributionEvidence `json:"evidence"`
}

type ActivitySummary struct {
	Commits  int `json:"commits"`
	Comments int `json:"comments"`
	Meetings int `json:"meetings"`
	Total    int `json:"total"`
}

type OutputSummary struct {
	Proposed       int `json:"proposed"`
	Verified       int `json:"verified"`
	Rejected       int `json:"rejected"`
	VerifiedImpact int `json:"verified_impact"`
}

type ContributionEvidence struct {
	EvidenceID string         `json:"evidence_id"`
	Kind       OutputKind     `json:"kind"`
	Title      string         `json:"title"`
	Locator    string         `json:"locator"`
	Status     EvidenceStatus `json:"status"`
	Impact     int            `json:"impact"`
	Origin     string         `json:"origin"`
}

type AuditEntry struct {
	ID      string            `json:"id"`
	At      time.Time         `json:"at"`
	Action  string            `json:"action"`
	Actor   string            `json:"actor"`
	Details map[string]string `json:"details,omitempty"`
}
