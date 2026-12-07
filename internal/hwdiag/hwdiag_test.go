package hwdiag

import "testing"

func TestBuildLedgerMatchesRuleInvariants(t *testing.T) {
	l := BuildLedger()

	byID := map[string]Diagnosis{}
	for _, d := range l.Diagnoses {
		byID[d.ID] = d
	}

	t.Run("teacher cause overrides model but retains verdict", func(t *testing.T) {
		d := byID["diag-init-sub-s03-q2-v1"]
		if d.FinalCause != "concept_confusion" || d.CauseSource != "teacher_confirmed" {
			t.Fatalf("teacher cause not applied: %+v", d)
		}
		if d.Model.Cause != "carelessness" || !d.Model.SupersededByTeacher {
			t.Fatalf("model verdict not retained with override flag: %+v", d.Model)
		}
		if d.TeacherCause == nil || d.TeacherCauseID != "tc-s03-q2" {
			t.Fatalf("teacher evidence missing")
		}
	})

	t.Run("teacher agreement keeps model verdict unflagged", func(t *testing.T) {
		d := byID["diag-init-sub-s04-q4-v1"]
		if d.FinalCause != "carelessness" || d.Model.SupersededByTeacher {
			t.Fatalf("agreed teacher cause should not flag model override: %+v", d)
		}
	})

	t.Run("carelessness always backed by slip evidence", func(t *testing.T) {
		for _, d := range l.Diagnoses {
			if d.Status != "active" || d.FinalCause != "carelessness" {
				continue
			}
			if !hasSlipSignal(d.Model.Signals) && d.CauseSource != "teacher_confirmed" {
				t.Fatalf("carelessness without per-answer evidence: %s", d.ID)
			}
		}
	})

	t.Run("revision supersedes old diagnoses with full linkage", func(t *testing.T) {
		old := byID["diag-init-sub-s02-q3-v1"]
		if old.Status != "superseded" ||
			old.SupersedeReason != "question_revision:rev-qamb-v2" {
			t.Fatalf("old diagnosis not superseded by revision: %+v", old)
		}
		fresh := byID["diag-rev-qamb-v2-sub-s02-q3-v1"]
		if fresh.Status != "active" || fresh.Replaces != old.ID ||
			fresh.FinalCause != "concept_confusion" {
			t.Fatalf("recalculated diagnosis linkage wrong: %+v", fresh)
		}
	})

	t.Run("ambiguity and concept confusion use separate codes", func(t *testing.T) {
		var v1Amb, v2Concept *GroupDiagnosis
		for i := range l.GroupDiagnoses {
			gd := &l.GroupDiagnoses[i]
			if gd.ID == "gd-g71-q-rope-amb-v1" {
				v1Amb = gd
			}
			if gd.ID == "gd-g71-q-rope-amb-v2" {
				v2Concept = gd
			}
		}
		if v1Amb.Cause != "question_ambiguity" || v1Amb.TeacherCauseID == "" {
			t.Fatalf("v1 ambiguity diagnosis wrong: %+v", v1Amb)
		}
		if v2Concept.Cause != "group_concept_confusion" || v2Concept.Replaces == "" {
			t.Fatalf("v2 recalculated concept diagnosis wrong: %+v", v2Concept)
		}
	})

	t.Run("every diagnosis binds submission and grading evidence", func(t *testing.T) {
		subs, grades := map[string]bool{}, map[string]bool{}
		for _, s := range l.Submissions {
			subs[s.ID] = true
		}
		for _, g := range l.GradingEvidence {
			grades[g.ID] = true
		}
		for _, d := range l.Diagnoses {
			if !subs[d.SubmissionID] || !grades[d.GradingEvidenceID] {
				t.Fatalf("diagnosis %s missing joint evidence", d.ID)
			}
		}
	})
}

func TestClassifierRejectsRateBasedCarelessness(t *testing.T) {
	q := findQuestion(BuildLedger().Questions, "q-frac-add")
	qv := findVersion(q, "v1")
	sub := Submission{ID: "x", Version: "v1", Answer: "2/5", Normalized: "2/5"}
	ge := GradingEvidence{ID: "g", Correct: false, Score: 0, MaxScore: 1}
	got := classifySubmission(qv, sub, ge)
	if got.cause == "carelessness" {
		t.Fatalf("unmatched wrong answer must not be careless by rate: %+v", got)
	}
}
