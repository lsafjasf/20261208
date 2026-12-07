package main

import (
	"flag"
	"fmt"
	"os"
)

const storePath = "data/store.json"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "replay":
		err = cmdReplay()
	case "migrate":
		err = cmdMigrate(os.Args[2:])
	case "evidence":
		err = cmdEvidence(os.Args[2:])
	case "confirm":
		err = cmdConfirm(os.Args[2:])
	case "report":
		err = cmdReport()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`用法:
  lessonrev replay                      重放本地 mock 版本差异并列出待修订范围
  lessonrev migrate  -plan PLAN-A       替换活动前逐项迁移材料/学习任务引用
  lessonrev evidence -class CLS-1 -note "..."  记录课堂证据
  lessonrev confirm  -plan PLAN-A -teacher 王老师  教师确认
  lessonrev report                      输出 JSON 存储内容`)
}

func buildImpact() (ImpactReport, CurriculumVersion, CurriculumVersion, []LessonPlan, []ClassSession) {
	oldV, newV := mockVersionV1(), mockVersionV2()
	diff := replayDiff(oldV, newV)
	plans, sessions := mockPlans(), mockSessions()
	return propagateImpact(oldV, newV, diff, plans, sessions), oldV, newV, plans, sessions
}

func cmdReplay() error {
	report, _, _, _, _ := buildImpact()
	fmt.Println(report.Diff)
	fmt.Println("受影响目标:", report.AffectedObjectives)
	fmt.Println("受影响章节:", report.AffectedChapters)
	fmt.Println("受影响活动:", report.AffectedActivities)
	for _, ps := range report.PlanScopes {
		fmt.Printf("教案 %s(%s) 待修订范围:\n", ps.PlanID, ps.Title)
		for _, it := range ps.Items {
			fmt.Printf("  %s [%s] %s\n", it.ActivityID, it.Action, it.Reason)
		}
	}
	fmt.Println("已完成课堂(保持原记录):")
	for _, c := range report.PreservedClasses {
		fmt.Println(" ", c)
	}
	return nil
}

func cmdMigrate(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	planID := fs.String("plan", "", "教案 ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *planID == "" {
		return fmt.Errorf("缺少 -plan 参数")
	}
	report, oldV, newV, _, sessions := buildImpact()
	var scope *PlanScope
	for i := range report.PlanScopes {
		if report.PlanScopes[i].PlanID == *planID {
			scope = &report.PlanScopes[i]
		}
	}
	if scope == nil {
		return fmt.Errorf("教案 %s 不在待修订范围", *planID)
	}
	st, err := loadStore(storePath)
	if err != nil {
		return err
	}
	materials, tasks := mockMaterials(), mockTasks()
	_, _, log, err := migratePlan(*scope, oldV, newV, materials, tasks, sessions, st)
	if err != nil {
		return err
	}
	for _, line := range log {
		fmt.Println(line)
	}
	if err := st.save(storePath); err != nil {
		return err
	}
	fmt.Println("迁移记录已写入", storePath)
	return nil
}

func cmdEvidence(args []string) error {
	fs := flag.NewFlagSet("evidence", flag.ContinueOnError)
	classID := fs.String("class", "", "课堂 ID")
	note := fs.String("note", "", "证据说明")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *classID == "" || *note == "" {
		return fmt.Errorf("缺少 -class 或 -note 参数")
	}
	st, err := loadStore(storePath)
	if err != nil {
		return err
	}
	st.Evidence = append(st.Evidence, Evidence{ClassID: *classID, Note: *note, Recorded: nowISO()})
	if err := st.save(storePath); err != nil {
		return err
	}
	fmt.Println("课堂证据已记录到", storePath)
	return nil
}

func cmdConfirm(args []string) error {
	fs := flag.NewFlagSet("confirm", flag.ContinueOnError)
	planID := fs.String("plan", "", "教案 ID")
	teacher := fs.String("teacher", "", "教师姓名")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *planID == "" || *teacher == "" {
		return fmt.Errorf("缺少 -plan 或 -teacher 参数")
	}
	st, err := loadStore(storePath)
	if err != nil {
		return err
	}
	st.Confirmations = append(st.Confirmations, Confirmation{PlanID: *planID, Teacher: *teacher, ConfirmedAt: nowISO()})
	if err := st.save(storePath); err != nil {
		return err
	}
	fmt.Println("教师确认已记录到", storePath)
	return nil
}

func cmdReport() error {
	data, err := os.ReadFile(storePath)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", storePath, err)
	}
	fmt.Println(string(data))
	return nil
}
