package hwdiag

import (
	"fmt"
	"sort"
	"strings"
)

type groupCell struct {
	sub  Submission
	ge   GradingEvidence
	diag Diagnosis
}

func (e *engine) latestCells(questionID, version string) map[string][]groupCell {
	byGroup := map[string][]groupCell{}
	diagBySub := map[string]Diagnosis{}
	for _, d := range e.ledger.Diagnoses {
		if d.RunID == "run-init" && d.Status == "active" {
			diagBySub[d.SubmissionID] = d
		}
	}
	grading := e.gradingByID()
	for _, sub := range e.ledger.Submissions {
		if sub.QuestionID != questionID {
			continue
		}
		d, ok := diagBySub[sub.ID]
		if !ok || d.QuestionVersion != version {
			continue
		}
		byGroup[sub.GroupID] = append(byGroup[sub.GroupID],
			groupCell{sub: sub, ge: grading[d.GradingEvidenceID], diag: d})
	}
	return byGroup
}

func (e *engine) buildClusters(cells []groupCell, qv *QuestionVersion) []Cluster {
	bucket := map[string][]string{}
	for _, c := range cells {
		if c.ge.Correct {
			continue
		}
		bucket[c.sub.Answer] = append(bucket[c.sub.Answer], c.sub.StudentID)
	}
	answers := make([]string, 0, len(bucket))
	for answer := range bucket {
		answers = append(answers, answer)
	}
	sort.Strings(answers)
	clusters := make([]Cluster, 0, len(answers))
	for _, answer := range answers {
		ids := append([]string(nil), bucket[answer]...)
		sort.Strings(ids)
		cluster := Cluster{Answer: answer, Count: len(ids), StudentIDs: ids}
		if p := matchPattern(qv, normalizeAnswer(answer)); p != nil {
			cluster.PatternCause = p.Cause
		}
		clusters = append(clusters, cluster)
	}
	return clusters
}

func clusterRepr(c Cluster) string {
	return fmt.Sprintf("%s×%d (%s)", c.Answer, c.Count, strings.Join(c.StudentIDs, ","))
}

func pct(rate float64) string {
	return fmt.Sprintf("%.0f%%", rate*100)
}

// buildInitialGroupDiagnoses 生成初始群体诊断。
// 重复出现且未编入学生错因目录的替代答案触发“歧义风险”，
// 仅标记题目侧风险，绝不把高错误率归因为个人粗心。
func (e *engine) buildInitialGroupDiagnoses() []GroupDiagnosis {
	out := []GroupDiagnosis{}
	for _, q := range e.ledger.Questions {
		qv := findVersion(&q, "v1")
		cellsByGroup := e.latestCells(q.ID, "v1")
		for _, group := range e.ledger.Groups {
			cells := cellsByGroup[group.ID]
			clusters := e.buildClusters(cells, qv)
			wrong := 0
			for _, c := range cells {
				if !c.ge.Correct {
					wrong++
				}
			}
			rate := float64(wrong) / float64(len(cells))
			gd := GroupDiagnosis{
				ID:      fmt.Sprintf("gd-%s-%s-v1", group.ID, q.ID),
				GroupID: group.ID, QuestionID: q.ID, QuestionVersion: "v1",
				ErrorRate: rate, GradedCount: len(cells), WrongCount: wrong,
				Clusters: clusters,
				History: []GroupHistoryEntry{{
					At: RunTime, From: "", To: "open", Reason: "initial_group_diagnosis",
				}},
				CreatedAt: RunTime, UpdatedAt: RunTime,
			}
			if uncatalogedRepeats(clusters) {
				gd.Cause = "question_ambiguity_risk"
				gd.Status = "open"
				gd.Signals = []string{"uncataloged-alternative-cluster"}
				gd.Basis = e.ambiguityBasis(rate, clusters)
				gd.RepresentativeAnswers = ambiguityRepr(clusters)
			} else {
				gd.Cause = "group_concept_confusion"
				gd.Status = "open"
				gd.Signals = []string{"cataloged-misconception-cluster"}
				conceptHits := countPatternHits(clusters, "concept_confusion")
				gd.Basis = fmt.Sprintf("群体错误率 %s；有 %d 份作答命中概念混淆模式，属共性概念缺口（教学侧），与题目歧义分开处理。",
					pct(rate), conceptHits)
				gd.RepresentativeAnswers = conceptRepr(clusters)
			}
			out = append(out, gd)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].GroupID != out[j].GroupID {
			return out[i].GroupID < out[j].GroupID
		}
		return out[i].QuestionID < out[j].QuestionID
	})
	return out
}

func uncatalogedRepeats(clusters []Cluster) bool {
	for _, c := range clusters {
		if c.Count >= 2 && c.PatternCause == "" {
			return true
		}
	}
	return false
}

func countPatternHits(clusters []Cluster, cause string) int {
	total := 0
	for _, c := range clusters {
		if c.PatternCause == cause {
			total += c.Count
		}
	}
	return total
}

func ambiguityRepr(clusters []Cluster) []string {
	for _, c := range clusters {
		if c.Count >= 2 && c.PatternCause == "" {
			return []string{clusterRepr(c)}
		}
	}
	return nil
}

func conceptRepr(clusters []Cluster) []string {
	best := (*Cluster)(nil)
	for i := range clusters {
		c := &clusters[i]
		if c.PatternCause != "concept_confusion" {
			continue
		}
		if best == nil || c.Count > best.Count {
			best = c
		}
	}
	if best == nil || best.Count < 2 {
		return nil
	}
	return []string{clusterRepr(*best)}
}

func (e *engine) ambiguityBasis(rate float64, clusters []Cluster) string {
	for _, c := range clusters {
		if c.Count >= 2 && c.PatternCause == "" {
			return fmt.Sprintf("群体错误率 %s；答案 %q 重复 %d 次且不匹配任何已知学生错因模式，疑似题目表述/答案存在歧义，应先修订题目并分别重开群体诊断，不得直接归因为个人粗心。",
				pct(rate), c.Answer, c.Count)
		}
	}
	return ""
}
