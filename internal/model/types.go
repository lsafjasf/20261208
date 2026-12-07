package model

// SchemaVersion identifies the on-disk JSON contract.
const SchemaVersion = "archive-entity-resolution/v1"

// Source is an archival citation. A Record is only traceable when it points at
// one of these entries and the entry carries a non-empty citation.
type Source struct {
	ID          string `json:"id"`
	Archive     string `json:"archive"`
	Collection  string `json:"collection,omitempty"`
	Item        string `json:"item,omitempty"`
	Citation    string `json:"citation"`
	AccessionNo string `json:"accessionNo,omitempty"`
	URL         string `json:"url,omitempty"`
	AccessedAt  string `json:"accessedAt,omitempty"`
}

// TimeSpan keeps both a human-readable historical expression and a machine
// sortable year range. EndYear is inclusive. StartYear == 0 means unknown.
type TimeSpan struct {
	Text      string `json:"text"`
	StartYear int    `json:"startYear"`
	EndYear   int    `json:"endYear"`
}

// Record is one observation copied from a source. It is immutable after
// import; its exact original name is never rewritten by a merge.
type Record struct {
	ID             string   `json:"id"`
	Kind           string   `json:"kind"` // person or place
	Name           string   `json:"name"`
	NormalizedName string   `json:"normalizedName"`
	SourceID       string   `json:"sourceId"`
	Context        string   `json:"context"`
	Place          string   `json:"place,omitempty"`
	Time           TimeSpan `json:"time"`
	ImportedAt     string   `json:"importedAt"`
}

// EntityStatus is the lifecycle of an entity node. Nodes are retained even
// after they stop being active, so the full revision chain can be replayed.
type EntityStatus string

const (
	StatusActive EntityStatus = "active"
	StatusMerged EntityStatus = "merged"
	StatusSplit  EntityStatus = "split"
)

// Entity is either a provisional entity for one record, a merge result, or
// a split result. RecordIDs always name exact source observations.
type Entity struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	Kind        string       `json:"kind"`
	Status      EntityStatus `json:"status"`
	Origin      string       `json:"origin"` // record, merge, split
	RecordIDs   []string     `json:"recordIds"`
	ParentIDs   []string     `json:"parentIds,omitempty"`
	MergedInto  string       `json:"mergedInto,omitempty"`
	SplitInto   []string     `json:"splitInto,omitempty"`
	Basis       []string     `json:"basis,omitempty"`
	Citations   []string     `json:"citations,omitempty"`
	CreatedAt   string       `json:"createdAt"`
	UpdatedAt   string       `json:"updatedAt"`
	RevisionID  string       `json:"revisionId"`
	SourceBatch string       `json:"sourceBatch,omitempty"`
}

// Batch records one idempotent replay/import of a fixture file.
type Batch struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	FileSHA256   string   `json:"fileSha256"`
	ReplayedAt   string   `json:"replayedAt"`
	SourceIDs    []string `json:"sourceIds"`
	RecordIDs    []string `json:"recordIds"`
	EntityIDs    []string `json:"entityIds"`
	SkippedIDs   []string `json:"skippedIds,omitempty"`
	RevisionID   string   `json:"revisionId"`
	AlreadyKnown bool     `json:"alreadyKnown,omitempty"`
}

// Revision is an immutable domain change in a SHA-256 hash chain.
type Revision struct {
	Seq       int      `json:"seq"`
	ID        string   `json:"id"`
	At        string   `json:"at"`
	Actor     string   `json:"actor"`
	Action    string   `json:"action"`
	InputIDs  []string `json:"inputIds,omitempty"`
	OutputIDs []string `json:"outputIds,omitempty"`
	RecordIDs []string `json:"recordIds,omitempty"`
	Basis     []string `json:"basis,omitempty"`
	Citations []string `json:"citations,omitempty"`
	Note      string   `json:"note,omitempty"`
	PrevHash  string   `json:"prevHash"`
	Hash      string   `json:"hash"`
}

// AccessEvent records who looked at or changed what, and when. It has its own
// hash chain so access provenance is retained with the same rigor as edits.
type AccessEvent struct {
	Seq      int               `json:"seq"`
	ID       string            `json:"id"`
	At       string            `json:"at"`
	Actor    string            `json:"actor"`
	Action   string            `json:"action"`
	Subject  string            `json:"subject,omitempty"`
	Detail   map[string]string `json:"detail,omitempty"`
	PrevHash string            `json:"prevHash"`
	Hash     string            `json:"hash"`
}

// State is the complete long-term JSON document.
type State struct {
	Schema    string        `json:"schema"`
	CreatedAt string        `json:"createdAt"`
	UpdatedAt string        `json:"updatedAt"`
	Sources   []Source      `json:"sources"`
	Records   []Record      `json:"records"`
	Entities  []Entity      `json:"entities"`
	Batches   []Batch       `json:"batches"`
	Revisions []Revision    `json:"revisions"`
	Access    []AccessEvent `json:"access"`
}
