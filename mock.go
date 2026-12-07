package coursecover

import (
	"fmt"
	"sort"
	"time"
)

// mockCatalog is the local, offline activity-candidate catalog. It is
// deterministic: no network, no randomness, no wall-clock dependence in
// the candidate bodies.
var mockCatalog = map[string][]struct {
	Title    string
	Template string
	Summary  string
	Evidence []Evidence
}{
	"OBJ-02": {
		{
			Title:    "候选活动：栈与队列真实问题建模工作坊（对齐 OBJ-02@v2）",
			Template: "stack-queue-modeling",
			Summary:  "以括号匹配、任务调度等真实问题为载体，要求学生选择栈/队列建模、实现并给出正确性验证。",
			Evidence: []Evidence{
				{Kind: "task-brief", Location: "candidates/CAND-OBJ-02-1/task-brief.md"},
				{Kind: "code-repo", Location: "candidates/CAND-OBJ-02-1/src"},
				{Kind: "rubric", Location: "candidates/CAND-OBJ-02-1/rubric.json"},
			},
		},
	},
	"OBJ-05": {
		{
			Title:    "候选活动：算法综合课程设计（对齐 OBJ-05@v2）",
			Template: "capstone-project",
			Summary:  "覆盖选题、算法实现、基准对比与分析报告的完整课程设计，要求代码、数据与评分证据齐备。",
			Evidence: []Evidence{
				{Kind: "report", Location: "candidates/CAND-OBJ-05-1/final-report.pdf"},
				{Kind: "code-repo", Location: "candidates/CAND-OBJ-05-1/repo"},
				{Kind: "defense-scores", Location: "candidates/CAND-OBJ-05-1/defense.json"},
			},
		},
		{
			Title:    "候选活动：课程设计证据答辩（对齐 OBJ-05@v2）",
			Template: "capstone-defense",
			Summary:  "小组答辩并现场复现关键性能数据，由教师按证据清单评分，补齐课程设计的评估证据链。",
			Evidence: []Evidence{
				{Kind: "defense-scores", Location: "candidates/CAND-OBJ-05-2/defense-scores.json"},
				{Kind: "benchmark", Location: "candidates/CAND-OBJ-05-2/benchmark.csv"},
			},
		},
	},
}

// GenerateCandidates produces local mock activity candidates for the
// objectives that still lack a strict exact-version activity. Candidates
// always point at the CURRENT objective key, so adopting one cannot
// reintroduce an old-identifier mismatch.
func GenerateCandidates(ds *Dataset, now time.Time) []Candidate {
	report := BuildReport(ds, now, ModeStrict)
	var out []Candidate
	seqByObjective := map[string]int{}
	for _, item := range report.Missing {
		if item.Kind != "no-exact-activity" {
			continue
		}
		objID := item.Objective.ID
		templates, known := mockCatalog[objID]
		if !known {
			templates = []struct {
				Title    string
				Template string
				Summary  string
				Evidence []Evidence
			}{{
				Title:    fmt.Sprintf("候选活动：%s 实践（对齐 %s）", item.Title, item.Objective.String()),
				Template: "generic-objective-practice",
				Summary:  fmt.Sprintf("围绕当前目标 %s 设计的实践活动，完成后须提交可核验的评估证据。", item.Objective.String()),
				Evidence: []Evidence{
					{Kind: "task-brief", Location: fmt.Sprintf("candidates/%s/task-brief.md", objID)},
					{Kind: "rubric", Location: fmt.Sprintf("candidates/%s/rubric.json", objID)},
				},
			}}
		}
		for _, t := range templates {
			seqByObjective[objID]++
			seq := seqByObjective[objID]
			cid := fmt.Sprintf("CAND-%s-%d", objID, seq)
			ev := make([]Evidence, len(t.Evidence))
			copy(ev, t.Evidence)
			// Rewrite placeholder locations so each candidate's evidence
			// template carries its own stable id.
			for i := range ev {
				ev[i].Location = rewriteCandidatePath(ev[i].Location, cid)
			}
			out = append(out, Candidate{
				ID:                cid,
				ObjectiveID:       objID,
				ObjectiveVersion:  item.Objective.Version,
				Title:             t.Title,
				ActivityVersion:   "v1",
				Summary:           t.Summary,
				Template:          t.Template,
				SuggestedEvidence: ev,
				Source:            "local-mock",
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func rewriteCandidatePath(loc, cid string) string {
	// Locations in the catalog already embed CAND-OBJ-xx-n in some
	// entries; normalize any candidates/<old>/ segment to the real id.
	const marker = "candidates/"
	if len(loc) < len(marker) {
		return loc
	}
	rest := loc[len(marker):]
	slash := -1
	for i, r := range rest {
		if r == '/' {
			slash = i
			break
		}
	}
	if slash < 0 {
		return loc
	}
	return marker + cid + rest[slash:]
}
