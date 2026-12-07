package courseanchor

const (
	SchemaVersion  = "courseanchor/v1"
	Generator      = "courseanchor-local-rule-mock-v1"
	AnchorChecker  = "courseanchor/anchor-verify-v1"
	SemanticStatus = "not_proven"
	FallbackReview = "manual_segment_review"
)

type Course struct {
	SchemaVersion  string    `json:"schema_version"`
	CourseID       string    `json:"course_id"`
	Title          string    `json:"title"`
	Language       string    `json:"language"`
	SourceStandard string    `json:"source_standard"`
	LockedAt       string    `json:"locked_at"`
	LockAlgorithm  string    `json:"lock_algorithm"`
	LockSHA256     string    `json:"lock_sha256,omitempty"`
	SourceRevision string    `json:"source_revision"`
	Segments       []Segment `json:"segments"`
	Anchors        []Anchor  `json:"anchors"`
	Terms          []Term    `json:"terms"`
}

type Segment struct {
	ID        string   `json:"id"`
	Order     int      `json:"order"`
	Title     string   `json:"title"`
	Text      string   `json:"text"`
	AnchorIDs []string `json:"anchor_ids"`
	TermIDs   []string `json:"term_ids"`
}

type Anchor struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	SegmentID      string    `json:"segment_id"`
	Label          string    `json:"label"`
	Value          string    `json:"value"`
	RequiredTokens []string  `json:"required_tokens"`
	Marker         string    `json:"marker,omitempty"`
	Source         SourceRef `json:"source"`
}

type SourceRef struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Anchor  string `json:"anchor,omitempty"`
	Locator string `json:"locator"`
}

type Term struct {
	ID                  string   `json:"id"`
	Surface             string   `json:"surface"`
	CanonicalDefinition string   `json:"canonical_definition"`
	AnchorID            string   `json:"anchor_id"`
	Aliases             []string `json:"aliases"`
}

type ReadingLevel struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Description  string `json:"description"`
	SentenceMode string `json:"sentence_mode"`
}

type Candidate struct {
	SchemaVersion       string       `json:"schema_version"`
	ID                  string       `json:"id"`
	CourseID            string       `json:"course_id"`
	ReadingLevel        ReadingLevel `json:"reading_level"`
	Generator           string       `json:"generator"`
	Seed                int          `json:"seed"`
	GeneratedAt         string       `json:"generated_at"`
	GlossaryFingerprint string       `json:"glossary_fingerprint"`
	Glossary            []Term       `json:"glossary"`
	Mappings            []Mapping    `json:"mappings"`
}

type CandidateSet struct {
	SchemaVersion       string      `json:"schema_version"`
	CourseID            string      `json:"course_id"`
	GeneratedAt         string      `json:"generated_at"`
	Generator           string      `json:"generator"`
	Seed                int         `json:"seed"`
	GlossaryFingerprint string      `json:"glossary_fingerprint"`
	Candidates          []Candidate `json:"candidates"`
}

type Mapping struct {
	SourceSegmentID    string   `json:"source_segment_id"`
	CandidateSegmentID string   `json:"candidate_segment_id"`
	Order              int      `json:"order"`
	Text               string   `json:"text"`
	AnchorIDs          []string `json:"anchor_ids"`
	TermIDs            []string `json:"term_ids"`
	PreservedTokens    []string `json:"preserved_tokens"`
	Transformations    []string `json:"transformations"`
}

type AnchorReport struct {
	SchemaVersion    string            `json:"schema_version"`
	CourseID         string            `json:"course_id"`
	CourseLockSHA256 string            `json:"course_lock_sha256"`
	GeneratedAt      string            `json:"generated_at"`
	Checker          string            `json:"checker"`
	AllPassed        bool              `json:"all_passed"`
	Reports          []CandidateReport `json:"reports"`
}

type CandidateReport struct {
	CandidateID              string         `json:"candidate_id"`
	ReadingLevelID           string         `json:"reading_level_id"`
	CourseIDMatch            bool           `json:"course_id_match"`
	Passed                   bool           `json:"passed"`
	MachineSemanticStatus    string         `json:"machine_semantic_status"`
	Fallback                 string         `json:"fallback"`
	GlossaryFingerprintMatch bool           `json:"glossary_fingerprint_match"`
	SegmentChecks            []SegmentCheck `json:"segment_checks"`
	CheckedAt                string         `json:"checked_at"`
	Checker                  string         `json:"checker"`
}

type SegmentCheck struct {
	SourceSegmentID           string        `json:"source_segment_id"`
	CandidateSegmentID        string        `json:"candidate_segment_id"`
	Passed                    bool          `json:"passed"`
	MappingFound              bool          `json:"mapping_found"`
	MissingAnchorIDs          []string      `json:"missing_anchor_ids"`
	UnexpectedAnchorIDs       []string      `json:"unexpected_anchor_ids"`
	MissingTermIDs            []string      `json:"missing_term_ids"`
	UnexpectedTermIDs         []string      `json:"unexpected_term_ids"`
	MissingNumberTokens       []string      `json:"missing_number_tokens"`
	UnexpectedNumberTokens    []string      `json:"unexpected_number_tokens"`
	MissingCitationMarkers    []string      `json:"missing_citation_markers"`
	UnexpectedCitationMarkers []string      `json:"unexpected_citation_markers"`
	AnchorChecks              []AnchorCheck `json:"anchor_checks"`
	TermChecks                []TermCheck   `json:"term_checks"`
}

type AnchorCheck struct {
	AnchorID       string   `json:"anchor_id"`
	Kind           string   `json:"kind"`
	Passed         bool     `json:"passed"`
	Reason         string   `json:"reason"`
	ExpectedTokens []string `json:"expected_tokens"`
	MissingTokens  []string `json:"missing_tokens"`
	MarkerOK       bool     `json:"marker_ok"`
}

type TermCheck struct {
	TermID                     string `json:"term_id"`
	Passed                     bool   `json:"passed"`
	SurfaceFound               bool   `json:"surface_found"`
	DefinitionFingerprintMatch bool   `json:"definition_fingerprint_match"`
	Reason                     string `json:"reason"`
}
