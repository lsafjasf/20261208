package alttext

import (
	"os"
	"path/filepath"
	"testing"

	"coursealt/courseware"
)

func sampleGroup() RegionGroup {
	box := courseware.Box{X: 10, Y: 20, Width: 100, Height: 80}
	record := AltRecord{
		PageID:      "p-01",
		RegionID:    "r-bar",
		Language:    "zh-CN",
		Alt:         "柱状图",
		PageVersion: "v3",
		ImageRev:    "rev-1",
		Box:         box,
		Status:      courseware.StatusOK,
		UpdatedAt:   fixedNow,
	}
	return RegionGroup{
		PageID:   "p-01",
		RegionID: "r-bar",
		Language: "zh-CN",
		Box:      box,
		Status:   courseware.StatusOK,
		Record:   record,
	}
}

func TestSaveAndReopenStore(t *testing.T) {
	root := t.TempDir()
	store, err := OpenStore(root)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	entry := LedgerEntry{
		Action: "edit", PageID: "p-01", RegionID: "r-bar", Language: "zh-CN",
		PageVersion: "v3", ImageRev: "rev-1", At: fixedNow,
	}
	if err := store.Save("C-1", sampleGroup(), entry); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// 重新打开同一目录，JSON 分组应完整保留。
	reopened, err := OpenStore(root)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	got, err := reopened.Get(GroupKey{PageID: "p-01", RegionID: "r-bar", Language: "zh-CN"})
	if err != nil {
		t.Fatalf("Get after reopen: %v", err)
	}
	if got.Record.Alt != "柱状图" || got.Record.PageVersion != "v3" {
		t.Fatalf("持久化数据异常：%+v", got.Record)
	}
	entries, err := reopened.Ledger()
	if err != nil || len(entries) != 1 || entries[0].Language != "zh-CN" {
		t.Fatalf("台账持久化异常：%v %v", entries, err)
	}
}

func TestSaveSameKeyOverwritesNotDuplicates(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	group := sampleGroup()
	entry := LedgerEntry{Action: "edit", PageID: "p-01", RegionID: "r-bar", Language: "zh-CN", At: fixedNow}
	if err := store.Save("C-1", group, entry); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	group.Record.Alt = "更新后的柱状图描述"
	if err := store.Save("C-1", group, entry); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	groups, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(groups) != 1 || groups[0].Record.Alt != "更新后的柱状图描述" {
		t.Fatalf("同键应覆盖而非新增：%+v", groups)
	}
	entries, _ := store.Ledger()
	if len(entries) != 2 {
		t.Fatalf("每次编辑都应追加台账，实际 %d 条", len(entries))
	}
}

func TestAuditReportSavedAsJSON(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	report := AuditReport{
		CourseID: "C-1",
		At:       fixedNow,
		Findings: []Finding{{
			PageID: "p-01", RegionID: "r-bar", Language: "zh-CN",
			Status: courseware.StatusStale, Detail: "旧图描述",
		}},
	}
	path, err := store.SaveReport(report)
	if err != nil {
		t.Fatalf("SaveReport: %v", err)
	}
	if _, err := os.Stat(filepath.Clean(path)); err != nil {
		t.Fatalf("审计报告未落盘：%v", err)
	}
}
