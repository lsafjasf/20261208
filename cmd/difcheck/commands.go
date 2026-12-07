package main

import (
	"fmt"
	"time"

	"difcheck/internal/analyze"
	"difcheck/internal/mockgen"
	"difcheck/internal/model"
	"difcheck/internal/storage"
)

const seed = 42

func (p paths) items() string     { return p.dataDir + "/items.json" }
func (p paths) thresh() string    { return p.dataDir + "/thresholds.json" }
func (p paths) notes() string     { return p.dataDir + "/teacher_notes.json" }
func (p paths) responses() string { return p.outputDir + "/responses.json" }
func (p paths) report() string    { return p.outputDir + "/report.json" }

func runGenerate(p paths) error {
	var itemFile model.ItemFile
	if err := storage.Load(p.items(), &itemFile); err != nil {
		return fmt.Errorf("读取题目失败: %w", err)
	}
	rf := mockgen.Generate(seed, itemFile.Items, time.Now().UTC().Format(time.RFC3339))
	if err := storage.SaveIndented(p.responses(), rf); err != nil {
		return err
	}
	fmt.Printf("已生成 mock 样本 %d 条，群体 %d 个 -> %s\n",
		len(rf.Responses), len(rf.Groups), p.responses())
	return nil
}

func runAnalyze(p paths) error {
	itemFile, th, noteFile, rf, err := loadInputs(p)
	if err != nil {
		return err
	}
	history := map[string][]analyze.VersionHistory{}
	var prev analyze.Report
	if err := storage.Load(p.report(), &prev); err == nil {
		history = prev.VersionHistory
	}

	report := analyze.Run(time.Now().UTC().Format(time.RFC3339),
		rf, itemFile.Items, th, noteFile.Notes, history)
	if err := storage.SaveIndented(p.report(), report); err != nil {
		return err
	}
	printSummary(report)
	return nil
}

func runRevise(p paths, itemID, newVersion, reason, textZH, textEN string) error {
	if itemID == "" || newVersion == "" || reason == "" {
		return fmt.Errorf("--item、--version、--reason 均为必填")
	}
	var itemFile model.ItemFile
	if err := storage.Load(p.items(), &itemFile); err != nil {
		return err
	}
	var rf model.ResponseFile
	if err := storage.Load(p.responses(), &rf); err != nil {
		return fmt.Errorf("请先运行 generate: %w", err)
	}

	idx := -1
	for i, it := range itemFile.Items {
		if it.ID == itemID {
			idx = i
		}
	}
	if idx < 0 {
		return fmt.Errorf("题目 %s 不存在", itemID)
	}
	item := itemFile.Items[idx]
	for _, ver := range item.Versions {
		if ver.Version == newVersion {
			return fmt.Errorf("版本 %s 已存在", newVersion)
		}
	}
	base := item.Versions[len(item.Versions)-1]
	revised := base
	revised.Version = newVersion
	revised.RevisedFrom = base.Version
	revised.RevisionReason = reason
	if textZH != "" {
		revised.Text["zh"] = textZH
	}
	if textEN != "" {
		revised.Text["en"] = textEN
	}
	item.Versions = append(item.Versions, revised)
	item.CurrentVersion = newVersion
	itemFile.Items[idx] = item
	if err := storage.SaveIndented(p.items(), itemFile); err != nil {
		return err
	}

	// 旧样本原样保留，仅为新版本补充 mock 作答，使旧统计可被重新评估。
	added := mockgen.GenerateForVersion(seed+int64(len(item.Versions)),
		item, newVersion, time.Now().UTC().Format(time.RFC3339),
		len(rf.Responses), rf.Groups)
	rf.Responses = append(rf.Responses, added...)
	if err := storage.SaveIndented(p.responses(), rf); err != nil {
		return err
	}
	fmt.Printf("题目 %s 新增版本 %s（基于 %s），保留旧版本与旧样本，新增作答 %d 条。\n",
		itemID, newVersion, base.Version, len(added))
	fmt.Println("下一步: 运行 analyze 重新评估；旧版本结果保留在 output/report.json 的 version_history 中。")
	return nil
}

func runNote(p paths, itemID, version, teacher, conclusion, note string) error {
	if itemID == "" || version == "" || teacher == "" || conclusion == "" || note == "" {
		return fmt.Errorf("note 子命令的所有 flag 均为必填")
	}
	var noteFile model.TeacherNoteFile
	if err := storage.Load(p.notes(), &noteFile); err != nil {
		return err
	}
	for _, n := range noteFile.Notes {
		if n.ItemID == itemID && n.Version == version {
			return fmt.Errorf("%s/%s 的教师说明已存在，如需更新请先编辑 data/teacher_notes.json", itemID, version)
		}
	}
	noteFile.Notes = append(noteFile.Notes, model.TeacherNote{
		ItemID: itemID, Version: version, Teacher: teacher,
		Conclusion: conclusion, Note: note,
		RecordedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err := storage.SaveIndented(p.notes(), noteFile); err != nil {
		return err
	}
	fmt.Printf("已记录 %s/%s 的教师说明 -> %s\n", itemID, version, p.notes())
	return nil
}

func loadInputs(p paths) (model.ItemFile, model.Thresholds, model.TeacherNoteFile, model.ResponseFile, error) {
	var itemFile model.ItemFile
	var th model.Thresholds
	var noteFile model.TeacherNoteFile
	var rf model.ResponseFile
	if err := storage.Load(p.items(), &itemFile); err != nil {
		return itemFile, th, noteFile, rf, fmt.Errorf("读取题目失败: %w", err)
	}
	if err := storage.Load(p.thresh(), &th); err != nil {
		return itemFile, th, noteFile, rf, fmt.Errorf("读取样本门槛失败: %w", err)
	}
	if err := storage.Load(p.notes(), &noteFile); err != nil {
		return itemFile, th, noteFile, rf, fmt.Errorf("读取教师说明失败: %w", err)
	}
	if err := storage.Load(p.responses(), &rf); err != nil {
		return itemFile, th, noteFile, rf, fmt.Errorf("读取 mock 样本失败，请先运行 generate: %w", err)
	}
	return itemFile, th, noteFile, rf, nil
}
