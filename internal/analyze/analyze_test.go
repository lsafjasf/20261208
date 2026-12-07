package analyze

import (
	"testing"

	"difcheck/internal/model"
)

func testData() (model.ResponseFile, []model.Item, model.Thresholds) {
	rf := model.ResponseFile{
		Groups: []model.Group{
			{ID: "R", Language: "zh", Curriculum: "v2024", Label: "ref"},
			{ID: "E", Language: "en", Curriculum: "v2024", Label: "english"},
			{ID: "S", Language: "en", Curriculum: "v2018", Label: "small"},
		},
	}
	item := model.Item{
		ID: "T1", CurrentVersion: "v1",
		Versions: []model.ItemVersion{{
			Version: "v1", Curriculum: "v2024", Answer: "A",
			Text: map[string]string{"zh": "q", "en": "q"},
			Options: map[string]map[string]string{
				"A": {"zh": "a", "en": "a"},
				"B": {"zh": "b", "en": "b"},
			},
		}},
	}
	// 参照组与英语大样本：正确率 80% vs 40%，差异显著；S 组仅 10 人。
	add := func(group string, n, correct int) {
		for k := 0; k < n; k++ {
			sel := "B"
			ok := k < correct
			if ok {
				sel = "A"
			}
			rf.Responses = append(rf.Responses, model.Response{
				ID: group + "-" + string(rune('a'+k)), GroupID: group,
				ItemID: "T1", ItemVersion: "v1", Selected: sel, Correct: ok,
			})
		}
	}
	add("R", 50, 40)
	add("E", 50, 20)
	add("S", 10, 2)

	th := model.Thresholds{MinGroupSample: 30, Alpha: 0.05, MinEffectSize: 0.15}
	return rf, []model.Item{item}, th
}

func findItem(items []ItemReport, id, ver string) ItemReport {
	for _, ir := range items {
		if ir.ItemID == id && ir.ItemVersion == ver {
			return ir
		}
	}
	return ItemReport{}
}

func TestSuspiciousRequiresTeacherNote(t *testing.T) {
	rf, items, th := testData()
	r := Run("now", rf, items, th, nil, nil)
	ir := findItem(r.Items, "T1", "v1")
	if ir.Status != StatusSuspicious {
		t.Fatalf("status = %q, want %q", ir.Status, StatusSuspicious)
	}
	if ir.TeacherNote != nil {
		t.Fatal("可疑项在缺少教师说明时不应附带说明")
	}

	notes := []model.TeacherNote{{ItemID: "T1", Version: "v1", Teacher: "t",
		Conclusion: "translation_bias", Note: "n"}}
	r2 := Run("now2", rf, items, th, notes, r.VersionHistory)
	ir2 := findItem(r2.Items, "T1", "v1")
	if ir2.Status != StatusReviewed || ir2.TeacherNote == nil {
		t.Fatalf("补充教师说明后 status = %q note=%v", ir2.Status, ir2.TeacherNote)
	}
}

func TestSmallSampleNeverBlamed(t *testing.T) {
	rf, items, th := testData()
	r := Run("now", rf, items, th, nil, nil)
	ir := findItem(r.Items, "T1", "v1")
	for _, c := range ir.Comparisons {
		if c.GroupID == "S" {
			if c.MeetsThreshold || c.Flagged {
				t.Fatalf("小样本群体不应被标记: %+v", c)
			}
		}
		if c.GroupID == "E" {
			if !c.Flagged || c.SuspectedCause != CauseTranslation {
				t.Fatalf("英语大样本应归因为翻译差异: %+v", c)
			}
		}
	}
}

func TestHistoryAccumulatesAndSupersedes(t *testing.T) {
	rf, items, th := testData()
	r1 := Run("t1", rf, items, th, nil, nil)

	revised := items[0]
	revised.CurrentVersion = "v2"
	revised.Versions = append(revised.Versions, model.ItemVersion{
		Version: "v2", RevisedFrom: "v1", Curriculum: "v2024", Answer: "A",
		Text: map[string]string{"zh": "q", "en": "q"},
		Options: map[string]map[string]string{
			"A": {"zh": "a", "en": "a"}, "B": {"zh": "b", "en": "b"},
		},
	})
	items[0] = revised
	// v2 样本只有 v2 作答时，v1 历史仍须保留。
	for i := range rf.Responses {
		rf.Responses[i].ItemVersion = "v2"
	}
	r2 := Run("t2", rf, items, th, nil, r1.VersionHistory)

	hist := r2.VersionHistory["T1"]
	if len(hist) != 2 {
		t.Fatalf("版本历史数 = %d, want 2", len(hist))
	}
	for _, vh := range hist {
		switch vh.ItemVersion {
		case "v1":
			if vh.Current || len(vh.Runs) != 1 {
				t.Fatalf("v1 应被取代且保留 1 次运行: %+v", vh)
			}
		case "v2":
			if !vh.Current || len(vh.Runs) != 1 {
				t.Fatalf("v2 应为当前版本且有 1 次运行: %+v", vh)
			}
		}
	}
	if ir := findItem(r2.Items, "T1", "v1"); ir.Status != StatusSuperseded {
		t.Fatalf("v1 status = %q, want %q", ir.Status, StatusSuperseded)
	}
}
