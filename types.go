package main

import "time"

const (
	KindMapping  = "schemaguard.structural-mapping/v1"
	KindEvidence = "schemaguard.run-evidence/v1"
	KindBasis    = "schemaguard.rollback-basis/v1"
	KindMigrated = "schemaguard.migration-output/v1"

	DefaultArtifactDir = "artifacts"
	GoDirective        = "1.24"

	BucketAuto     = "autoMigratable"
	BucketBlockers = "blockers"
	BucketWatch    = "watchlist"
	BucketNoImpact = "noImpact"

	DecisionAuto     = "auto"
	DecisionBlocked  = "blocked"
	DecisionWatch    = "watch"
	DecisionNoImpact = "no_impact"

	VerdictCompatible   = "compatible"
	VerdictIncompatible = "incompatible"
	VerdictUndetermined = "undetermined"
)

// FileRef is a hash-pinned reference to one artifact produced by a run.
type FileRef struct {
	Role   string `json:"role"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes,omitempty"`
	Source string `json:"source,omitempty"`
}

// FieldSpec describes one physical schema field at a version.
type FieldSpec struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
}

// ValueMismatch records one sampled old value that the new type cannot hold.
type ValueMismatch struct {
	Row      int    `json:"row"`
	Value    any    `json:"value"`
	JSONType string `json:"jsonType"`
	Reason   string `json:"reason"`
}

// Containment is the pre-migration value-fit verdict for one field change.
type Containment struct {
	Verdict       string          `json:"verdict"`
	Reason        string          `json:"reason"`
	OldType       string          `json:"oldType"`
	NewType       string          `json:"newType"`
	CheckedValues int             `json:"checkedValues"`
	FittedValues  int             `json:"fittedValues"`
	Mismatches    []ValueMismatch `json:"mismatches,omitempty"`
}

// TaskView is the schema-version comparison result for one downstream task.
type TaskView struct {
	TaskID                 string `json:"taskId"`
	TaskName               string `json:"taskName"`
	Status                 string `json:"status"`
	PinnedVersion          string `json:"pinnedVersion"`
	OldSchemaVersion       string `json:"oldSchemaVersion"`
	NewSchemaVersion       string `json:"newSchemaVersion"`
	VersionState           string `json:"versionState"`
	Active                 bool   `json:"active"`
	Running                bool   `json:"running"`
	ReferencesChangedField bool   `json:"referencesChangedField"`
}

// AffectedTask explains why a mapping matters to one downstream task.
type AffectedTask struct {
	TaskID        string `json:"taskId"`
	TaskName      string `json:"taskName"`
	Status        string `json:"status"`
	PinnedVersion string `json:"pinnedVersion"`
	Reference     string `json:"reference"`
	Usage         string `json:"usage"`
	Active        bool   `json:"active"`
	Running       bool   `json:"running"`
	RiskOpen      bool   `json:"riskOpen"`
	Action        string `json:"action"`
}

// Mapping is one structural change with its migration decision and evidence.
type Mapping struct {
	MappingID                  string         `json:"mappingId"`
	LogicalKey                 string         `json:"logicalKey"`
	ChangeKind                 string         `json:"changeKind"`
	MappingMode                string         `json:"mappingMode"`
	Transform                  string         `json:"transform"`
	OldField                   *FieldSpec     `json:"oldField,omitempty"`
	NewField                   *FieldSpec     `json:"newField,omitempty"`
	Decision                   string         `json:"decision"`
	Bucket                     string         `json:"bucket"`
	AutoMigratable             bool           `json:"autoMigratable"`
	RequiresRunningTaskRestart bool           `json:"requiresRunningTaskRestart"`
	Containment                *Containment   `json:"containment,omitempty"`
	AffectedTasks              []AffectedTask `json:"affectedTasks"`
	Reasons                    []string       `json:"reasons"`
	Blockers                   []string       `json:"blockers,omitempty"`
	WatchReasons               []string       `json:"watchReasons,omitempty"`
}

// VersionComparison pairs the schema versions with the task dependency views.
type VersionComparison struct {
	SchemaID   string     `json:"schemaId"`
	OldVersion string     `json:"oldVersion"`
	NewVersion string     `json:"newVersion"`
	Tasks      []TaskView `json:"tasks"`
}

// Summary aggregates the gating counts and the overall structural risk state.
type Summary struct {
	TotalStructuralMappings int    `json:"totalStructuralMappings"`
	ChangedFields           int    `json:"changedFields"`
	AutoMigratable          int    `json:"autoMigratable"`
	Blockers                int    `json:"blockers"`
	Watchlist               int    `json:"watchlist"`
	NoImpact                int    `json:"noImpact"`
	RunningTasks            int    `json:"runningTasks"`
	ActiveTasks             int    `json:"activeTasks"`
	RunningAffectedTasks    int    `json:"runningAffectedTasks"`
	OpenStructuralRisk      bool   `json:"openStructuralRisk"`
	FullMigrationAllowed    bool   `json:"fullMigrationAllowed"`
	AutomaticSubsetAllowed  bool   `json:"automaticSubsetAllowed"`
	RiskMessage             string `json:"riskMessage"`
}

// Plan is the schema-vs-dependency comparison and the classified mapping plan.
type Plan struct {
	VersionComparison VersionComparison `json:"versionComparison"`
	Mappings          []*Mapping        `json:"mappings"`
	AutoMigratable    []*Mapping        `json:"autoMigratable"`
	Blockers          []*Mapping        `json:"blockers"`
	Watchlist         []*Mapping        `json:"watchlist"`
	NoImpact          []*Mapping        `json:"noImpact"`
	Summary           Summary           `json:"summary"`
}

// RecordSet is the deterministic local mock payload with mixed JSON types.
type RecordSet struct {
	Seed   int              `json:"seed"`
	Source string           `json:"source"`
	Rows   []map[string]any `json:"rows"`
}

// MigratedFile is the automatic-subset migration output.
type MigratedFile struct {
	Kind               string    `json:"kind"`
	RunID              string    `json:"runId"`
	GeneratedAt        time.Time `json:"generatedAt"`
	AppliedMappingIDs  []string  `json:"appliedMappingIds"`
	UnresolvedFieldIDs []string  `json:"unresolvedFieldIds"`
	Records            RecordSet `json:"records"`
}

// InverseMapping describes how to reverse one applied automatic mapping.
type InverseMapping struct {
	MappingID string `json:"mappingId"`
	OldField  string `json:"oldField"`
	NewField  string `json:"newField"`
	Transform string `json:"transform"`
}

// RollbackBasis is the per-run rollback evidence written before migration.
type RollbackBasis struct {
	Kind                  string           `json:"kind"`
	RunID                 string           `json:"runId"`
	CreatedAt             time.Time        `json:"createdAt"`
	Command               string           `json:"command"`
	MappingPath           string           `json:"mappingPath"`
	MappingSHA256         string           `json:"mappingSha256"`
	OriginalRecordsPath   string           `json:"originalRecordsPath"`
	OriginalRecordsSHA256 string           `json:"originalRecordsSha256"`
	OriginalRecordCount   int              `json:"originalRecordCount"`
	BeforeSnapshotPath    string           `json:"beforeSnapshotPath"`
	BeforeSnapshotSHA256  string           `json:"beforeSnapshotSha256"`
	MigratedRecordsPath   string           `json:"migratedRecordsPath"`
	MigratedSHA256        string           `json:"migratedSha256"`
	CurrentRecordsPath    string           `json:"currentRecordsPath"`
	AppliedMappingIDs     []string         `json:"appliedMappingIds"`
	InverseMappings       []InverseMapping `json:"inverseMappings"`
	RollbackSteps         []string         `json:"rollbackSteps"`
	Status                string           `json:"status"`
}

// MappingFile is the standalone structural mapping JSON document.
type MappingFile struct {
	Kind           string    `json:"kind"`
	RunID          string    `json:"runId"`
	GeneratedAt    time.Time `json:"generatedAt"`
	ScenarioSource string    `json:"scenarioSource"`
	Inputs         []FileRef `json:"inputs"`
	Plan           Plan      `json:"plan"`
}

// RunEvidence is the immutable per-run evidence record.
type RunEvidence struct {
	Kind                string        `json:"kind"`
	RunID               string        `json:"runId"`
	Command             string        `json:"command"`
	StartedAt           time.Time     `json:"startedAt"`
	FinishedAt          time.Time     `json:"finishedAt"`
	GoVersion           string        `json:"goVersion"`
	GoDirective         string        `json:"goDirective"`
	StandardLibraryOnly bool          `json:"standardLibraryOnly"`
	ArtifactRoot        string        `json:"artifactRoot"`
	ScenarioSource      string        `json:"scenarioSource"`
	Inputs              []FileRef     `json:"inputs"`
	Outputs             []FileRef     `json:"outputs"`
	Plan                Plan          `json:"plan"`
	Rollback            RollbackBasis `json:"rollback"`
	Message             string        `json:"message"`
}

// IndexEntry is one append-only line in runs/index.jsonl.
type IndexEntry struct {
	RunID     string    `json:"runId"`
	Kind      string    `json:"kind"`
	File      string    `json:"file"`
	SHA256    string    `json:"sha256"`
	WrittenAt time.Time `json:"writtenAt"`
}
