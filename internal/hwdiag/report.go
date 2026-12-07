package hwdiag

import "sort"

var causeLabels = map[string]string{
	"carelessness":      "粗心/笔误",
	"concept_confusion": "概念混淆",
	"correct":           "正确",
	"misread":           "审题错误",
	"calculation_error": "计算失误候选",
}

func BuildReport(l *Ledger) *Report {
	active, superseded := splitDiagnoses(l)
	r := &Report{
		Format:      "hwdiag-report/1",
		GeneratedAt: RunTime,
		Assignment:  l.Assignment,
		Totals: ReportTotals{
			Students:            len(l.Students),
			Groups:              len(l.Groups),
			Questions:           len(l.Questions),
			QuestionVersions:    countVersions(l),
			Submissions:         len(l.Submissions),
			GradingRecords:      len(l.GradingEvidence),
			ActiveDiagnoses:     len(active),
			SupersededDiagnoses: len(superseded),
			TeacherCauses:       len(l.TeacherCauses),
			QuestionRevisions:   len(l.QuestionRevision),
			GroupReruns:         len(l.GroupReruns),
		},
		TeacherCauses:     l.TeacherCauses,
		QuestionRevisions: l.QuestionRevision,
		GroupReruns:       l.GroupReruns,
	}
	r.CauseCounts = buildCauseCounts(active)
	r.GroupStats = buildGroupStats(l, active)
	r.QuestionStats = buildQuestionStats(l, active)
	r.TeacherOverrides = buildOverrides(l)
	r.RepresentativeAnswers = buildRepresentatives(l)
	r.ConceptVsAmbiguity = buildConceptVsAmbiguity(l)
	r.RuleChecks = buildRuleChecks(l, r)
	return r
}

func splitDiagnoses(l *Ledger) (active, superseded []Diagnosis) {
	for _, d := range l.Diagnoses {
		if d.Status == "active" {
			active = append(active, d)
		} else {
			superseded = append(superseded, d)
		}
	}
	return active, superseded
}

func countVersions(l *Ledger) int {
	n := 0
	for _, q := range l.Questions {
		n += len(q.Versions)
	}
	return n
}

func buildCauseCounts(active []Diagnosis) []CauseCount {
	order := []string{"carelessness", "concept_confusion", "correct", "misread"}
	counts := map[string]*CauseCount{}
	for _, name := range order {
		counts[name] = &CauseCount{Cause: name, Label: causeLabels[name]}
	}
	for _, d := range active {
		c, ok := counts[d.FinalCause]
		if !ok {
			continue
		}
		c.ActiveCount++
		if d.CauseSource == "teacher_confirmed" {
			c.TeacherConfirmed++
		} else {
			c.ModelOnly++
		}
	}
	out := make([]CauseCount, 0, len(order))
	for _, name := range order {
		if counts[name].ActiveCount > 0 {
			out = append(out, *counts[name])
		}
	}
	return out
}

func buildGroupStats(l *Ledger, active []Diagnosis) []GroupStat {
	out := make([]GroupStat, 0, len(l.Groups))
	for _, g := range l.Groups {
		st := GroupStat{GroupID: g.ID, GroupName: g.Name}
		for _, d := range active {
			if d.GroupID != g.ID {
				continue
			}
			st.ActiveDiagnoses++
			if d.FinalCause == "correct" {
				st.CorrectDiagnoses++
			} else {
				st.WrongDiagnoses++
			}
			if d.CauseSource == "teacher_confirmed" {
				st.TeacherConfirmed++
			}
		}
		st.ErrorRate = roundRate(float64(st.WrongDiagnoses) / float64(st.ActiveDiagnoses))
		out = append(out, st)
	}
	return out
}

func buildQuestionStats(l *Ledger, active []Diagnosis) []QuestionStat {
	type key struct{ q, v string }
	latestVersion := map[string]string{}
	for _, q := range l.Questions {
		latestVersion[q.ID] = q.Versions[len(q.Versions)-1].Version
	}
	agg := map[key]*QuestionStat{}
	order := []key{}
	for _, d := range active {
		k := key{d.QuestionID, d.QuestionVersion}
		if agg[k] == nil {
			agg[k] = &QuestionStat{QuestionID: k.q, QuestionVersion: k.v}
			order = append(order, k)
		}
		agg[k].ActiveDiagnoses++
		if d.FinalCause != "correct" {
			agg[k].Wrong++
		}
	}
	out := []QuestionStat{}
	for _, qid := range []string{"q-frac-add", "q-frac-mul", "q-linear-eq", "q-rope-amb"} {
		k := key{qid, latestVersion[qid]}
		st := agg[k]
		st.ErrorRate = roundRate(float64(st.Wrong) / float64(st.ActiveDiagnoses))
		out = append(out, *st)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].QuestionID < out[j].QuestionID })
	return out
}

func roundRate(r float64) float64 {
	return float64(int(r*100+0.5)) / 100
}
