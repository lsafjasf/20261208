package alttext

import (
	"errors"
	"strings"
	"testing"
	"time"

	"coursealt/courseware"
)

const fixedNow = "2026-12-08T02:00:00Z"

func newTestEditor(t *testing.T) (*Editor, *courseware.MockSource, *Store) {
	t.Helper()
	source := courseware.NewMockSource()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	editor := NewEditor(store, source).WithClock(func() time.Time {
		clock, _ := time.Parse(time.RFC3339, fixedNow)
		return clock
	})
	return editor, source, store
}

const zhBarAlt = "柱状图：2026 Q3 产品线销售额，单位万元，系列为笔记本、平板、手表，笔记本 820 万元最高"

func TestEditRecordsLanguageAndPageVersion(t *testing.T) {
	editor, _, store := newTestEditor(t)
	record, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "zh-CN", Alt: zhBarAlt,
	})
	if err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if record.PageVersion != "v3" || record.ImageRev == "" {
		t.Fatalf("页面版本/图像修订未记录：%+v", record)
	}
	if record.UpdatedAt != fixedNow {
		t.Fatalf("编辑时间未记录：%s", record.UpdatedAt)
	}
	groups, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(groups) != 1 || groups[0].Language != "zh-CN" || groups[0].Status != courseware.StatusOK {
		t.Fatalf("分组落盘异常：%+v", groups)
	}
	entries, err := store.Ledger()
	if err != nil || len(entries) != 1 {
		t.Fatalf("台账异常：%v %v", entries, err)
	}
	if entries[0].Language != "zh-CN" || entries[0].PageVersion != "v3" {
		t.Fatalf("台账缺少语言/页面版本：%+v", entries[0])
	}
}

func TestUnknownLanguageRejected(t *testing.T) {
	editor, _, _ := newTestEditor(t)
	_, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "ja-JP", Alt: zhBarAlt,
	})
	if !errors.Is(err, ErrUnknownLanguage) {
		t.Fatalf("期望 ErrUnknownLanguage，实际 %v", err)
	}
}

func TestChartMismatchRejected(t *testing.T) {
	editor, _, _ := newTestEditor(t)
	_, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "zh-CN",
		Alt: "一张示意图",
	})
	if !errors.Is(err, ErrChartMismatch) {
		t.Fatalf("期望 ErrChartMismatch，实际 %v", err)
	}
}

func TestFormulaRequiresSpoken(t *testing.T) {
	editor, _, _ := newTestEditor(t)
	_, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-formula", Language: "zh-CN",
		Alt: "环比增长率公式截图",
	})
	if !errors.Is(err, ErrFormulaNeedsSpoken) {
		t.Fatalf("期望 ErrFormulaNeedsSpoken，实际 %v", err)
	}

	record, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-formula", Language: "zh-CN",
		Alt:    "环比增长率公式截图",
		Spoken: "g 等于 V t 减 V t 减 1 再除以 V t 减 1",
	})
	if err != nil {
		t.Fatalf("带口头描述应通过：%v", err)
	}
	if record.Spoken == "" {
		t.Fatal("口头描述未保存")
	}
}

func TestDecorativeRejectsVerboseAlt(t *testing.T) {
	editor, _, _ := newTestEditor(t)
	record, err := editor.MarkDecorative("p-02", "r-ornament", "zh-CN")
	if err != nil {
		t.Fatalf("MarkDecorative: %v", err)
	}
	if record.Alt != "" || record.Status != courseware.StatusOK {
		t.Fatalf("装饰图应为空 alt 且状态正常：%+v", record)
	}
	_, err = editor.Edit(EditRequest{
		PageID: "p-02", RegionID: "r-ornament", Language: "zh-CN",
		Alt: "非常详细的装饰纹样描述",
	})
	if !errors.Is(err, ErrDecorativeVerbose) {
		t.Fatalf("期望 ErrDecorativeVerbose，实际 %v", err)
	}
}

func TestCrossPageReuseRejected(t *testing.T) {
	editor, _, _ := newTestEditor(t)
	lineAlt := "折线图：近 6 个月日活用户，单位万人，系列为日活，11 月达到 410 万人峰值"
	if _, err := editor.Edit(EditRequest{
		PageID: "p-02", RegionID: "r-line", Language: "zh-CN", Alt: lineAlt,
	}); err != nil {
		t.Fatalf("写入折线图描述：%v", err)
	}
	_, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "zh-CN", Alt: lineAlt,
	})
	if !errors.Is(err, ErrCrossPageReuse) {
		t.Fatalf("期望 ErrCrossPageReuse，实际 %v", err)
	}

	// 同一页面内不同区域允许相同措辞，不构成跨页面复用。
	other, err := editor.Edit(EditRequest{
		PageID: "p-02", RegionID: "r-illust", Language: "zh-CN", Alt: "讲师讲解插图",
	})
	if err != nil {
		t.Fatalf("同页面编辑不应被复用规则拦截：%v", err)
	}
	_ = other
}

func TestStaleAfterImageReplacement(t *testing.T) {
	editor, source, _ := newTestEditor(t)
	if _, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "zh-CN", Alt: zhBarAlt,
	}); err != nil {
		t.Fatalf("初始编辑：%v", err)
	}

	if _, err := source.MutateImage("p-01", "r-bar", "Q4 柱状图", &courseware.ChartFacts{
		ChartType: "bar",
		Title:     "2026 Q4 产品线销售额",
		Unit:      "万元",
		Series:    []string{"笔记本", "平板", "手表", "耳机"},
		Highlight: "耳机 960 万元最高",
	}, nil); err != nil {
		t.Fatalf("MutateImage: %v", err)
	}

	report, err := editor.Audit()
	if err != nil {
		t.Fatalf("Audit: %v", err)
	}
	foundStale := false
	for _, finding := range report.Findings {
		if finding.RegionID == "r-bar" && finding.Status == courseware.StatusStale {
			foundStale = true
			if !strings.Contains(finding.Detail, "v4") {
				t.Fatalf("stale 详情应指向新版本：%s", finding.Detail)
			}
		}
	}
	if !foundStale {
		t.Fatalf("换图后应审计出 stale，实际 %+v", report.Findings)
	}

	// 按新图表信息修正后，该区域不再是问题项。
	if _, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "zh-CN",
		Alt: "柱状图：2026 Q4 产品线销售额，单位万元，系列为笔记本、平板、手表、耳机，耳机 960 万元最高",
	}); err != nil {
		t.Fatalf("修正编辑：%v", err)
	}
	report, err = editor.Audit()
	if err != nil {
		t.Fatalf("二次 Audit: %v", err)
	}
	for _, finding := range report.Findings {
		if finding.RegionID == "r-bar" && finding.Language == "zh-CN" {
			t.Fatalf("修正后不应再有该区域问题：%+v", finding)
		}
	}
}

func TestAuditRefreshesGroupStatus(t *testing.T) {
	editor, source, store := newTestEditor(t)
	if _, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "zh-CN", Alt: zhBarAlt,
	}); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if _, err := source.MutateImage("p-01", "r-bar", "Q4", &courseware.ChartFacts{
		ChartType: "bar", Title: "2026 Q4 产品线销售额", Unit: "万元",
		Series: []string{"耳机"}, Highlight: "耳机 960 万元最高",
	}, nil); err != nil {
		t.Fatalf("MutateImage: %v", err)
	}
	if _, err := editor.Audit(); err != nil {
		t.Fatalf("Audit: %v", err)
	}
	group, err := store.Get(GroupKey{PageID: "p-01", RegionID: "r-bar", Language: "zh-CN"})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if group.Status != courseware.StatusStale || group.Record.Status != courseware.StatusStale {
		t.Fatalf("分组与记录状态都应刷新为 stale：%+v", group)
	}
}

func TestPreviewMarksStaleAndMissing(t *testing.T) {
	editor, source, _ := newTestEditor(t)
	if _, err := editor.Edit(EditRequest{
		PageID: "p-01", RegionID: "r-bar", Language: "zh-CN", Alt: zhBarAlt,
	}); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if _, err := source.MutateImage("p-01", "r-bar", "Q4", &courseware.ChartFacts{
		ChartType: "bar", Title: "2026 Q4 产品线销售额", Unit: "万元",
		Series: []string{"耳机"}, Highlight: "耳机 960 万元最高",
	}, nil); err != nil {
		t.Fatalf("MutateImage: %v", err)
	}
	report, err := editor.BuildPreview()
	if err != nil {
		t.Fatalf("BuildPreview: %v", err)
	}
	statuses := map[string]courseware.AccessibilityStatus{}
	for _, row := range report.Rows {
		statuses[row.RegionID+"/"+row.Language] = row.Status
	}
	if statuses["r-bar/zh-CN"] != courseware.StatusStale {
		t.Fatalf("换图后预览应为 stale：%v", statuses["r-bar/zh-CN"])
	}
	if statuses["r-formula/en"] != courseware.StatusMissing {
		t.Fatalf("未填写语言应显示 missing：%v", statuses["r-formula/en"])
	}

	var builder strings.Builder
	if err := report.RenderText(&builder); err != nil {
		t.Fatalf("RenderText: %v", err)
	}
	if !strings.Contains(builder.String(), "描述旧图") {
		t.Fatal("预览文本应提示描述旧图")
	}
}
