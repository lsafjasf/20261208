package model

import "time"

// VersionCoord 是写入 JSON 账本的版本坐标，任何产物都靠它互相定位。
type VersionCoord struct {
	LineageID    string `json:"lineage_id"`
	Version      int    `json:"version"`
	ContentHash  string `json:"content_hash"`
	RevisionHash string `json:"revision_hash"`
	EventIndex   int    `json:"event_index"`
}

// ArtifactRef 是产物之间互相对照用的引用，携带完整版本坐标。
type ArtifactRef struct {
	ArtifactID  string       `json:"artifact_id"`
	Kind        string       `json:"kind"`
	CandidateID string       `json:"candidate_id"`
	Coord       VersionCoord `json:"coord"`
}

// QueryArtifact 保留候选查询及人工选择结论。
type QueryArtifact struct {
	Coord     VersionCoord  `json:"coord"`
	RequestID string        `json:"request_id"`
	Candidate Candidate     `json:"candidate"`
	Replay    ReplayResult  `json:"replay"`
	CrossRefs []ArtifactRef `json:"cross_refs"`
}

// TableArtifact 是表格结果，绑定查询版本坐标。
type TableArtifact struct {
	Coord       VersionCoord       `json:"coord"`
	QueryRef    ArtifactRef        `json:"query_ref"`
	Explanation Explanation        `json:"explanation"`
	Values      map[string]float64 `json:"values"`
	CrossRefs   []ArtifactRef      `json:"cross_refs"`
}

// ChartArtifact 是图结果，查询版本与可视化配置绑定。
type ChartArtifact struct {
	Coord       VersionCoord       `json:"coord"`
	QueryRef    ArtifactRef        `json:"query_ref"`
	Viz         VizConfig          `json:"viz"`
	Explanation Explanation        `json:"explanation"`
	Values      map[string]float64 `json:"values"`
	CrossRefs   []ArtifactRef      `json:"cross_refs"`
}

// Summary 是摘要，携带口径对照结论与三方互查引用。
type Summary struct {
	Coord              VersionCoord     `json:"coord"`
	RequestID          string           `json:"request_id"`
	Text               string           `json:"text"`
	Reconcile          Reconciliation   `json:"reconcile"`
	RejectedCandidates []RejectedChoice `json:"rejected_candidates"`
	CrossRefs          []ArtifactRef    `json:"cross_refs"`
}

// RejectedChoice 保留另一候选未被采用的原因，供后续撤销时追溯。
type RejectedChoice struct {
	CandidateID string    `json:"candidate_id"`
	Reason      string    `json:"reason"`
	DecidedAt   time.Time `json:"decided_at"`
	Source      string    `json:"source"`
}

// Bundle 是同一次发布的整组关联结果（查询/表格/图/摘要）。
type Bundle struct {
	Coord          VersionCoord  `json:"coord"`
	LineageID      string        `json:"lineage_id"`
	RequestID      string        `json:"request_id"`
	Status         string        `json:"status"`
	Query          QueryArtifact `json:"query"`
	Table          TableArtifact `json:"table"`
	Chart          ChartArtifact `json:"chart"`
	Summary        Summary       `json:"summary"`
	Selection      Selection     `json:"selection"`
	PublishedAt    time.Time     `json:"published_at"`
	WithdrawnAt    *time.Time    `json:"withdrawn_at,omitempty"`
	WithdrawReason string        `json:"withdraw_reason,omitempty"`
	SnapshotPath   string        `json:"snapshot_path,omitempty"`
}

// Selection 记录人工选择及落选候选的保留原因。
type Selection struct {
	ChosenCandidateID  string           `json:"chosen_candidate_id"`
	ChosenReason       string           `json:"chosen_reason"`
	RejectedCandidates []RejectedChoice `json:"rejected_candidates"`
	DecidedBy          string           `json:"decided_by"`
	DecidedAt          time.Time        `json:"decided_at"`
}

// PublishBlocked 记录因数值冲突被拦截、不得发布的尝试。
type PublishBlocked struct {
	CandidateID string             `json:"candidate_id"`
	Reasons     []string           `json:"reasons"`
	Conflicts   []KeyValueConflict `json:"conflicts"`
	BlockedAt   time.Time          `json:"blocked_at"`
}

// RollbackRecord 记录一次回退及其撤回的整组结果。
type RollbackRecord struct {
	TargetCoord       VersionCoord `json:"target_coord"`
	WithdrawnVersions []int        `json:"withdrawn_versions"`
	Reason            string       `json:"reason"`
	RolledBackAt      time.Time    `json:"rolled_back_at"`
}

// 事件类型常量，账本只追加、不可原地修改。
const (
	EventRequestIngested   = "request_ingested"
	EventCandidateReplayed = "candidate_replayed"
	EventBundlePublished   = "bundle_published"
	EventPublishBlocked    = "publish_blocked"
	EventBundleRolledBack  = "bundle_rolled_back"
)

// Event 是账本中的一条不可变记录。
type Event struct {
	Index        int            `json:"index"`
	Type         string         `json:"type"`
	LineageID    string         `json:"lineage_id"`
	Version      int            `json:"version"`
	RevisionHash string         `json:"revision_hash"`
	Timestamp    time.Time      `json:"timestamp"`
	Payload      map[string]any `json:"payload"`
}
