package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func stateFlag(fs *flag.FlagSet) *string {
	return fs.String("state", "pipeline.json", "状态文件路径")
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	state := stateFlag(fs)
	cpu := fs.Int("cpu", 8, "资源总容量 CPU")
	mem := fs.Int("mem", 16384, "资源总容量 MB")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if _, err := os.Stat(*state); err == nil {
		return fmt.Errorf("状态文件已存在: %s", *state)
	}
	p := &Pipeline{
		Version:     1,
		Capacity:    Resource{CPU: *cpu, Mem: *mem},
		Submissions: map[string]string{},
	}
	if err := savePipeline(*state, p); err != nil {
		return err
	}
	fmt.Printf("已初始化 %s（容量 cpu=%d mem=%dMB，版本 1）\n", *state, *cpu, *mem)
	return nil
}

func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	state := stateFlag(fs)
	id := fs.String("id", "", "步骤 ID")
	cmd := fs.String("cmd", "", "执行命令")
	cpu := fs.Int("cpu", 1, "占用 CPU")
	mem := fs.Int("mem", 512, "占用内存 MB")
	produces := fs.String("produces", "", "产出物，逗号分隔")
	consumes := fs.String("consumes", "", "前置产物，逗号分隔")
	checkpoint := fs.Bool("checkpoint", false, "设为回退点")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" || *cmd == "" {
		return fmt.Errorf("必须提供 -id 与 -cmd")
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	if s, _ := p.findStep(*id); s != nil {
		return fmt.Errorf("步骤 %q 已存在", *id)
	}
	p.Steps = append(p.Steps, &Step{
		ID:         *id,
		Command:    *cmd,
		Resources:  Resource{CPU: *cpu, Mem: *mem},
		Produces:   splitCSV(*produces),
		Consumes:   splitCSV(*consumes),
		Checkpoint: *checkpoint,
		Status:     StatusPending,
	})
	p.recomputeDeps()
	p.Version++
	p.LastOp = &OpRecord{Op: "add", At: now(), Scope: []string{*id}}
	if err := savePipeline(*state, p); err != nil {
		return err
	}
	fmt.Printf("已添加步骤 %s（版本 %d）\n", *id, p.Version)
	return nil
}

// cmdSetParam 修改参数，并联动重算资源占用与后续依赖。
func cmdSetParam(args []string) error {
	fs := flag.NewFlagSet("set-param", flag.ContinueOnError)
	state := stateFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 3 {
		return fmt.Errorf("用法: set-param <步骤ID> <参数名> <值>")
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	step, _ := p.findStep(rest[0])
	if step == nil {
		return fmt.Errorf("步骤 %q 不存在", rest[0])
	}
	if step.Status == StatusDone || step.Status == StatusRunning {
		return fmt.Errorf("步骤 %q 已执行，不可修改参数", step.ID)
	}
	if step.Params == nil {
		step.Params = map[string]string{}
	}
	step.Params[rest[1]] = rest[2]
	applyParamEffects(step)

	before := depsSnapshot(p.Steps)
	p.recomputeDeps()
	affected := []string{step.ID}
	for i, s := range p.Steps {
		if !equalStrings(before[i], s.DependsOn) {
			affected = append(affected, s.ID)
		}
	}
	p.Version++
	p.LastOp = &OpRecord{Op: "set-param", At: now(), Scope: affected}
	if err := savePipeline(*state, p); err != nil {
		return err
	}
	fmt.Printf("已更新 %s 的 %s=%s（版本 %d），联动范围: %s\n",
		step.ID, rest[1], rest[2], p.Version, strings.Join(affected, ", "))
	return nil
}

// applyParamEffects 让参数变化反映到资源占用与产出物上。
func applyParamEffects(s *Step) {
	if v, ok := s.Params["cpu"]; ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			s.Resources.CPU = n
		}
	}
	if v, ok := s.Params["memMB"]; ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			s.Resources.Mem = n
		}
	}
	if v, ok := s.Params["output"]; ok && v != "" {
		s.Produces = []string{v}
	}
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	state := stateFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	fmt.Printf("版本 %d，容量 cpu=%d mem=%dMB\n", p.Version, p.Capacity.CPU, p.Capacity.Mem)
	for i, s := range p.Steps {
		mark := " "
		if s.Checkpoint {
			mark = "◆"
		}
		fmt.Printf("%s [%d] %-10s %-8s cpu=%d mem=%dMB deps=[%s] $ %s\n",
			mark, i, s.ID, s.Status, s.Resources.CPU, s.Resources.Mem,
			strings.Join(s.DependsOn, ","), s.Command)
	}
	for _, r := range p.Releases {
		fmt.Printf("释放点 %s @%s：释放 [%s] cpu=%d mem=%dMB（%s）\n",
			r.ReleasePoint, r.At, strings.Join(r.Steps, ","), r.Released.CPU, r.Released.Mem, r.Reason)
	}
	if p.LastOp != nil {
		fmt.Printf("最近操作 %s @%s，范围: %s\n", p.LastOp.Op, p.LastOp.At, strings.Join(p.LastOp.Scope, ", "))
	}
	return nil
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := parts[:0]
	for _, x := range parts {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func depsSnapshot(steps []*Step) [][]string {
	snap := make([][]string, len(steps))
	for i, s := range steps {
		snap[i] = append([]string(nil), s.DependsOn...)
	}
	return snap
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
