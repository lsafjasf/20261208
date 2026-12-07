package main

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
)

// checkSafety 返回安全前置条件问题列表（无问题则返回 nil）。
func checkSafety(p *Pipeline) []string {
	var problems []string
	for i, s := range p.Steps {
		if s.Resources.CPU > p.Capacity.CPU || s.Resources.Mem > p.Capacity.Mem {
			problems = append(problems, fmt.Sprintf(
				"步骤 %s 需求 cpu=%d mem=%dMB 超出容量", s.ID, s.Resources.CPU, s.Resources.Mem))
		}
		for _, art := range s.Consumes {
			found := false
			for j := i - 1; j >= 0; j-- {
				if contains(p.Steps[j].Produces, art) {
					found = true
					break
				}
			}
			if !found {
				problems = append(problems, fmt.Sprintf(
					"步骤 %s 的前置产物 %q 没有更早的生产者", s.ID, art))
			}
		}
	}
	// 每个回退点区间内的占用总和不得超过容量（区间内资源同时持有）。
	seg := Resource{}
	var segIDs []string
	for _, s := range p.Steps {
		seg.CPU += s.Resources.CPU
		seg.Mem += s.Resources.Mem
		segIDs = append(segIDs, s.ID)
		if s.Checkpoint {
			if seg.CPU > p.Capacity.CPU || seg.Mem > p.Capacity.Mem {
				problems = append(problems, fmt.Sprintf(
					"回退区间 [%s] 合计占用 cpu=%d mem=%dMB 超出容量",
					strings.Join(segIDs, ","), seg.CPU, seg.Mem))
			}
			seg = Resource{}
			segIDs = nil
		}
	}
	if len(segIDs) > 0 && (seg.CPU > p.Capacity.CPU || seg.Mem > p.Capacity.Mem) {
		problems = append(problems, fmt.Sprintf(
			"末尾区间 [%s] 合计占用 cpu=%d mem=%dMB 超出容量（缺少回退点）",
			strings.Join(segIDs, ","), seg.CPU, seg.Mem))
	}
	return problems
}

// cmdValidate 共同校验流程版本与安全前置条件。
func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	state := stateFlag(fs)
	expect := fs.Int("expect-version", -1, "期望的流程版本（乐观并发校验）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	ok := true
	if *expect >= 0 && *expect != p.Version {
		fmt.Printf("版本冲突：期望 %d，当前 %d\n", *expect, p.Version)
		ok = false
	}
	for _, prob := range checkSafety(p) {
		fmt.Println("前置条件不满足:", prob)
		ok = false
	}
	if !ok {
		return fmt.Errorf("校验未通过")
	}
	fmt.Printf("校验通过（版本 %d）\n", p.Version)
	return nil
}

func locked(s *Step) bool {
	return s.Status == StatusDone || s.Status == StatusRunning
}

// moveConflicts 计算把 from 位置的步骤移动到 to 位置时的全部冲突。
func moveConflicts(p *Pipeline, from, to int) []string {
	var conflicts []string
	step := p.Steps[from]
	if locked(step) {
		conflicts = append(conflicts, fmt.Sprintf(
			"步骤 %s 已执行（%s），不可被重排覆盖", step.ID, step.Status))
	}
	lo, hi := from, to
	if lo > hi {
		lo, hi = hi, lo
	}
	for i := lo; i <= hi; i++ {
		if i != from && locked(p.Steps[i]) {
			conflicts = append(conflicts, fmt.Sprintf(
				"目标路径越过已执行步骤 %s，会覆盖其执行顺序", p.Steps[i].ID))
		}
	}
	order := make([]*Step, 0, len(p.Steps))
	for i, s := range p.Steps {
		if i != from {
			order = append(order, s)
		}
	}
	if to > len(order) {
		to = len(order)
	}
	order = append(order[:to], append([]*Step{step}, order[to:]...)...)
	pos := map[string]int{}
	for i, s := range order {
		pos[s.ID] = i
	}
	for _, s := range order {
		for _, dep := range s.DependsOn {
			if pos[dep] > pos[s.ID] {
				conflicts = append(conflicts, fmt.Sprintf(
					"依赖冲突：%s 依赖 %s，但新顺序中 %s 在其之前", s.ID, dep, dep))
			}
		}
	}
	seg := Resource{}
	var segIDs []string
	for _, s := range order {
		seg.CPU += s.Resources.CPU
		seg.Mem += s.Resources.Mem
		segIDs = append(segIDs, s.ID)
		if s.Checkpoint {
			if seg.CPU > p.Capacity.CPU || seg.Mem > p.Capacity.Mem {
				conflicts = append(conflicts, fmt.Sprintf(
					"资源冲突：回退区间 [%s] 合计 cpu=%d mem=%dMB 超出容量",
					strings.Join(segIDs, ","), seg.CPU, seg.Mem))
			}
			seg = Resource{}
			segIDs = nil
		}
	}
	if len(segIDs) > 0 && (seg.CPU > p.Capacity.CPU || seg.Mem > p.Capacity.Mem) {
		conflicts = append(conflicts, fmt.Sprintf(
			"资源冲突：末尾区间 [%s] 合计 cpu=%d mem=%dMB 超出容量",
			strings.Join(segIDs, ","), seg.CPU, seg.Mem))
	}
	return conflicts
}

// cmdMove 拖动步骤到目标下标，冲突时展示并拒绝。
func cmdMove(args []string) error {
	fs := flag.NewFlagSet("move", flag.ContinueOnError)
	state := stateFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 2 {
		return fmt.Errorf("用法: move <步骤ID> <目标位置>")
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	step, from := p.findStep(rest[0])
	if step == nil {
		return fmt.Errorf("步骤 %q 不存在", rest[0])
	}
	to, err := strconv.Atoi(rest[1])
	if err != nil || to < 0 || to >= len(p.Steps) {
		return fmt.Errorf("目标位置无效: %s", rest[1])
	}
	if from == to {
		fmt.Println("位置未变化")
		return nil
	}
	if conflicts := moveConflicts(p, from, to); len(conflicts) > 0 {
		for _, c := range conflicts {
			fmt.Println("冲突:", c)
		}
		return fmt.Errorf("拖动被拒绝（%d 个冲突）", len(conflicts))
	}
	if to < from {
		copy(p.Steps[to+1:from+1], p.Steps[to:from])
	} else {
		copy(p.Steps[from:to], p.Steps[from+1:to+1])
	}
	p.Steps[to] = step
	p.recomputeDeps()
	p.Version++
	p.LastOp = &OpRecord{Op: "move", At: now(), Scope: []string{step.ID}}
	if err := savePipeline(*state, p); err != nil {
		return err
	}
	fmt.Printf("已移动 %s: %d -> %d（版本 %d）\n", step.ID, from, to, p.Version)
	return nil
}
