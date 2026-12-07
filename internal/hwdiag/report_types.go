package hwdiag

type ReportTotals struct {
	Students            int `json:"students"`
	Groups              int `json:"groups"`
	Questions           int `json:"questions"`
	QuestionVersions    int `json:"questionVersions"`
	Submissions         int `json:"submissions"`
	GradingRecords      int `json:"gradingRecords"`
	ActiveDiagnoses     int `json:"activeDiagnoses"`
	SupersededDiagnoses int `json:"supersededDiagnoses"`
	TeacherCauses       int `json:"teacherCauses"`
	QuestionRevisions   int `json:"questionRevisions"`
	GroupReruns         int `json:"groupReruns"`
}

type CauseCount struct {
	Cause            string `json:"cause"`
	Label            string `json:"label"`
	ActiveCount      int    `json:"activeCount"`
	TeacherConfirmed int    `json:"teacherConfirmed"`
	ModelOnly        int    `json:"modelOnly"`
}

type GroupStat struct {
	GroupID          string  `json:"groupId"`
	GroupName        string  `json:"groupName"`
	ActiveDiagnoses  int     `json:"activeDiagnoses"`
	WrongDiagnoses   int     `json:"wrongDiagnoses"`
	CorrectDiagnoses int     `json:"correctDiagnoses"`
	ErrorRate        float64 `json:"errorRate"`
	TeacherConfirmed int     `json:"teacherConfirmed"`
}

type QuestionStat struct {
	QuestionID      string  `json:"questionId"`
	QuestionVersion string  `json:"questionVersion"`
	ActiveDiagnoses int     `json:"activeDiagnoses"`
	Wrong           int     `json:"wrong"`
	ErrorRate       float64 `json:"errorRate"`
}

type TeacherOverride struct {
	DiagnosisID    string `json:"diagnosisId"`
	StudentID      string `json:"studentId"`
	StudentName    string `json:"studentName"`
	GroupID        string `json:"groupId"`
	QuestionID     string `json:"questionId"`
	SubmissionID   string `json:"submissionId"`
	ModelCause     string `json:"modelCause"`
	TeacherCause   string `json:"teacherCause"`
	Teacher        string `json:"teacher"`
	TeacherCauseID string `json:"teacherCauseId"`
	Note           string `json:"note"`
}

type RepresentativeAnswer struct {
	Cause             string `json:"cause"`
	CauseLabel        string `json:"causeLabel"`
	DiagnosisID       string `json:"diagnosisId"`
	StudentID         string `json:"studentId"`
	StudentName       string `json:"studentName"`
	GroupID           string `json:"groupId"`
	QuestionID        string `json:"questionId"`
	QuestionVersion   string `json:"questionVersion"`
	SubmissionID      string `json:"submissionId"`
	SubmissionVersion string `json:"submissionVersion"`
	Answer            string `json:"answer"`
	GradingEvidenceID string `json:"gradingEvidenceId"`
	ModelSignal       string `json:"modelSignal"`
	Source            string `json:"source"`
}

type RuleCheck struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail"`
}

type ConceptVsAmbiguity struct {
	ConceptIndividualCount   int      `json:"conceptIndividualCount"`
	ConceptGroupDiagnoses    []string `json:"conceptGroupDiagnoses"`
	AmbiguityTeacherCauses   []string `json:"ambiguityTeacherCauses"`
	AmbiguityRevisions       []string `json:"ambiguityRevisions"`
	AmbiguityGroupDiagnoses  []string `json:"ambiguityGroupDiagnoses"`
	AmbiguityClusterExamples []string `json:"ambiguityClusterExamples"`
	Note                     string   `json:"note"`
}

type Report struct {
	Format                string                 `json:"format"`
	GeneratedAt           string                 `json:"generatedAt"`
	Assignment            Assignment             `json:"assignment"`
	Totals                ReportTotals           `json:"totals"`
	CauseCounts           []CauseCount           `json:"causeCounts"`
	GroupStats            []GroupStat            `json:"groupStats"`
	QuestionStats         []QuestionStat         `json:"questionStats"`
	TeacherOverrides      []TeacherOverride      `json:"teacherOverrides"`
	TeacherCauses         []TeacherCause         `json:"teacherCauses"`
	QuestionRevisions     []QuestionRevision     `json:"questionRevisions"`
	GroupReruns           []GroupRerun           `json:"groupReruns"`
	ConceptVsAmbiguity    ConceptVsAmbiguity     `json:"conceptVsAmbiguity"`
	RepresentativeAnswers []RepresentativeAnswer `json:"representativeAnswers"`
	RuleChecks            []RuleCheck            `json:"ruleChecks"`
}
