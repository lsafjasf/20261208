package hwdiag

type ModelVerdict struct {
	Cause               string   `json:"cause"`
	Confidence          float64  `json:"confidence"`
	Signals             []string `json:"signals"`
	Basis               string   `json:"basis"`
	RuleVersion         string   `json:"ruleVersion"`
	Concept             string   `json:"concept,omitempty"`
	SupersededByTeacher bool     `json:"supersededByTeacher,omitempty"`
}

type Diagnosis struct {
	ID                string        `json:"id"`
	RunID             string        `json:"runId"`
	StudentID         string        `json:"studentId"`
	StudentName       string        `json:"studentName"`
	GroupID           string        `json:"groupId"`
	QuestionID        string        `json:"questionId"`
	QuestionVersion   string        `json:"questionVersion"`
	SubmissionID      string        `json:"submissionId"`
	SubmissionVersion string        `json:"submissionVersion"`
	GradingEvidenceID string        `json:"gradingEvidenceId"`
	FinalCause        string        `json:"finalCause"`
	CauseSource       string        `json:"causeSource"`
	Concept           string        `json:"concept,omitempty"`
	Model             ModelVerdict  `json:"model"`
	TeacherCauseID    string        `json:"teacherCauseId,omitempty"`
	TeacherCause      *TeacherCause `json:"teacherCause,omitempty"`
	EvidenceSummary   []string      `json:"evidenceSummary"`
	Representative    bool          `json:"representative,omitempty"`
	Status            string        `json:"status"`
	SupersedeReason   string        `json:"supersedeReason,omitempty"`
	SupersededBy      string        `json:"supersededBy,omitempty"`
	Replaces          string        `json:"replaces,omitempty"`
	CreatedAt         string        `json:"createdAt"`
}

type Cluster struct {
	Answer       string   `json:"answer"`
	Count        int      `json:"count"`
	StudentIDs   []string `json:"studentIds"`
	PatternCause string   `json:"patternCause,omitempty"`
}

type GroupHistoryEntry struct {
	At     string `json:"at"`
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
	RefID  string `json:"refId,omitempty"`
}

type GroupDiagnosis struct {
	ID                    string              `json:"id"`
	GroupID               string              `json:"groupId"`
	QuestionID            string              `json:"questionId"`
	QuestionVersion       string              `json:"questionVersion"`
	Cause                 string              `json:"cause"`
	Status                string              `json:"status"`
	ErrorRate             float64             `json:"errorRate"`
	GradedCount           int                 `json:"gradedCount"`
	WrongCount            int                 `json:"wrongCount"`
	Clusters              []Cluster           `json:"clusters"`
	Signals               []string            `json:"signals"`
	Basis                 string              `json:"basis"`
	TeacherCauseID        string              `json:"teacherCauseId,omitempty"`
	SupersededBy          string              `json:"supersededBy,omitempty"`
	RevisionID            string              `json:"revisionId,omitempty"`
	RerunID               string              `json:"rerunId,omitempty"`
	Replaces              string              `json:"replaces,omitempty"`
	RepresentativeAnswers []string            `json:"representativeAnswers,omitempty"`
	History               []GroupHistoryEntry `json:"history"`
	CreatedAt             string              `json:"createdAt"`
	UpdatedAt             string              `json:"updatedAt"`
}

type DiagnosisRun struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	QuestionID   string   `json:"questionId,omitempty"`
	RevisionID   string   `json:"revisionId,omitempty"`
	GroupIDs     []string `json:"groupIds,omitempty"`
	DiagnosisIDs []string `json:"diagnosisIds"`
	Status       string   `json:"status"`
	StartedAt    string   `json:"startedAt"`
	CompletedAt  string   `json:"completedAt"`
}

type GroupRerun struct {
	ID                   string   `json:"id"`
	BatchID              string   `json:"batchId"`
	QuestionID           string   `json:"questionId"`
	RevisionID           string   `json:"revisionId"`
	FromVersion          string   `json:"fromVersion"`
	ToVersion            string   `json:"toVersion"`
	GroupID              string   `json:"groupId"`
	Status               string   `json:"status"`
	AffectedSubmissionID []string `json:"affectedSubmissionIds"`
	OldDiagnosisIDs      []string `json:"oldDiagnosisIds"`
	NewDiagnosisIDs      []string `json:"newDiagnosisIds"`
	OldGroupDiagnosisID  string   `json:"oldGroupDiagnosisId"`
	NewGroupDiagnosisID  string   `json:"newGroupDiagnosisId"`
	ReopenedAt           string   `json:"reopenedAt"`
	CompletedAt          string   `json:"completedAt"`
	Note                 string   `json:"note"`
}

type Event struct {
	Seq     int    `json:"seq"`
	At      string `json:"at"`
	Type    string `json:"type"`
	Message string `json:"message"`
	RefID   string `json:"refId"`
}

type Ledger struct {
	Format           string             `json:"format"`
	Module           string             `json:"module"`
	CreatedAt        string             `json:"createdAt"`
	UpdatedAt        string             `json:"updatedAt"`
	Assignment       Assignment         `json:"assignment"`
	Groups           []Group            `json:"groups"`
	Students         []Student          `json:"students"`
	Questions        []Question         `json:"questions"`
	Submissions      []Submission       `json:"submissions"`
	GradingEvidence  []GradingEvidence  `json:"gradingEvidence"`
	TeacherCauses    []TeacherCause     `json:"teacherCauses"`
	QuestionRevision []QuestionRevision `json:"questionRevisions"`
	DiagnosisRuns    []DiagnosisRun     `json:"diagnosisRuns"`
	GroupReruns      []GroupRerun       `json:"groupReruns"`
	GroupDiagnoses   []GroupDiagnosis   `json:"groupDiagnoses"`
	Diagnoses        []Diagnosis        `json:"diagnoses"`
	Events           []Event            `json:"events"`
	EventSeq         int                `json:"eventSeq"`
}
