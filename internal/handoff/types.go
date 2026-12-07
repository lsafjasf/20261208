package handoff

// Kind distinguishes the two hand-off scope units that must be signed off
// independently: work tasks and source documents.
type Kind string

const (
	KindTask     Kind = "task"
	KindDocument Kind = "document"
)

// Access describes who may read a scope item. A zero-value Access denies
// everyone; Public explicitly opens the item to all receivers.
type Access struct {
	Public       bool     `json:"public,omitempty"`
	AllowedTeams []string `json:"allowed_teams,omitempty"`
}

// Lifecycle records whether a source document is still usable and when it
// will be taken offline.
type Lifecycle struct {
	State      string `json:"state"`
	SunsetDate string `json:"sunset_date,omitempty"`
}

// ScopeItem is one independently signed unit of the hand-off. Document items
// carry version/lifecycle metadata; task items reference the documents they
// depend on.
type ScopeItem struct {
	ID          string     `json:"id"`
	Kind        Kind       `json:"kind"`
	Title       string     `json:"title,omitempty"`
	Owner       string     `json:"owner,omitempty"`
	Version     string     `json:"version,omitempty"`
	Lifecycle   *Lifecycle `json:"lifecycle,omitempty"`
	Access      Access     `json:"access"`
	Documents   []string   `json:"documents,omitempty"`
	Attachments []string   `json:"attachments,omitempty"`
}

// Scope is the hand-off manifest: the full set of tasks and documents that
// the receiving team is expected to accept.
type Scope struct {
	HandoffID    string      `json:"handoff_id"`
	FromTeam     string      `json:"from_team,omitempty"`
	ToTeam       string      `json:"to_team,omitempty"`
	ReceiverTeam string      `json:"receiver_team"`
	CreatedAt    string      `json:"created_at,omitempty"`
	Items        []ScopeItem `json:"items"`
}

// Receipt is the receiver's per-item sign-off. Document receipts pin the
// signed version; task receipts pin the versions of every document the task
// depends on.
type Receipt struct {
	ItemID           string            `json:"item_id"`
	Confirmed        bool              `json:"confirmed"`
	SignedBy         string            `json:"signed_by,omitempty"`
	SignedAt         string            `json:"signed_at,omitempty"`
	SignedVersion    string            `json:"signed_version,omitempty"`
	DocumentVersions map[string]string `json:"document_versions,omitempty"`
	Note             string            `json:"note,omitempty"`
}

// ReceiptFile wraps the per-item receipts so hand-off IDs can be cross-checked.
type ReceiptFile struct {
	HandoffID string    `json:"handoff_id"`
	Receipts  []Receipt `json:"receipts"`
}

// MaterialStatus describes readiness of a replacement artifact.
type MaterialStatus string

const (
	MaterialReady      MaterialStatus = "ready"
	MaterialDraft      MaterialStatus = "draft"
	MaterialInProgress MaterialStatus = "in_progress"
	MaterialPending    MaterialStatus = "pending"
	MaterialMissing    MaterialStatus = "missing"
)

// Material is a replacement artifact offered in place of a sunsetting source
// document.
type Material struct {
	ID      string         `json:"id"`
	Title   string         `json:"title,omitempty"`
	Status  MaterialStatus `json:"status"`
	Ref     string         `json:"ref,omitempty"`
	Version string         `json:"version,omitempty"`
}

func (m Material) Ready() bool { return m.Status == MaterialReady }

// Gap is a known hole in replacement coverage. Open blocking gaps prevent the
// hand-off; open non-blocking gaps are reported but may remain pending.
type Gap struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status"`
	Blocking    bool   `json:"blocking,omitempty"`
}

func (g Gap) Open() bool { return g.Status == "open" }

// DocumentReplacement groups the offered materials and known gaps for one
// source document.
type DocumentReplacement struct {
	Materials []Material `json:"materials,omitempty"`
	Gaps      []Gap      `json:"gaps,omitempty"`
}

// ReplacementFile maps source document IDs to their replacement plans.
type ReplacementFile struct {
	HandoffID string                         `json:"handoff_id"`
	Documents map[string]DocumentReplacement `json:"documents"`
}

// Attachment is one entry in the local mock attachment inventory.
type Attachment struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Ref  string `json:"ref,omitempty"`
}

// AttachmentInventory is the JSON backing the local mock attachment service.
type AttachmentInventory struct {
	Attachments []Attachment `json:"attachments"`
}

// AttachmentResolver is the seam used by the evaluator. The CLI plugs in the
// local mock inventory; tests can provide a deterministic stub.
type AttachmentResolver interface {
	Lookup(id string) (Attachment, bool)
}
