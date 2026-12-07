package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"strings"
)

// execute 顺序执行 pending 步骤；mockFail 非空时对应步骤被 mock 为失败。
// 返回是否全部完成。
func execute(p *Pipeline, mockFail string) bool {
	held := map[string]Resource{} // 当前区间内的占用：步骤ID -> 资源
	lastCheckpoint := "start"
	for _, s := range p.Steps {
		if s.Status != StatusPending {
			if s.Status == StatusDone {
				held[s.ID] = s.Resources
				if s.Checkpoint {
					held = map[string]Resource{}
					lastCheckpoint = s.ID
				}
			}
			continue
		}
		for _, dep := range s.DependsOn {
			d, _ := p.findStep(dep)
			if d == nil || d.Status != StatusDone {
				fmt.Printf("跳过 %s：依赖 %s 未完成\n", s.ID, dep)
				return false
			}
		}
		s.Status = StatusRunning
		if s.ID == mockFail {
			s.Status = StatusFailed
			fmt.Printf("步骤 %s 失败（mock）\n", s.ID)
			rollback(p, held, lastCheckpoint, "步骤 "+s.ID+" 失败")
			return false
		}
		s.Status = StatusDone
		fmt.Printf("步骤 %s 完成：%s\n", s.ID, s.Command)
		held[s.ID] = s.Resources
		if s.Checkpoint {
			held = map[string]Resource{}
			lastCheckpoint = s.ID
		}
	}
	return true
}

// rollback 把最近回退点之后的占用释放，并记录释放点。
func rollback(p *Pipeline, held map[string]Resource, releasePoint, reason string) {
	var steps []string
	total := Resource{}
	for id, r := range held {
		steps = append(steps, id)
		total.CPU += r.CPU
		total.Mem += r.Mem
		if s, _ := p.findStep(id); s != nil {
			s.Status = StatusReleased
		}
	}
	p.Releases = append(p.Releases, ReleaseRecord{
		At:           now(),
		ReleasePoint: releasePoint,
		Reason:       reason,
		Steps:        steps,
		Released:     total,
	})
	fmt.Printf("已释放到回退点 %s：[%s] cpu=%d mem=%dMB\n",
		releasePoint, strings.Join(steps, ","), total.CPU, total.Mem)
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	state := stateFlag(fs)
	mockFail := fs.String("mock-fail", "", "mock 制造指定步骤失败")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	if problems := checkSafety(p); len(problems) > 0 {
		for _, prob := range problems {
			fmt.Println("前置条件不满足:", prob)
		}
		return fmt.Errorf("安全前置条件校验未通过，拒绝执行")
	}
	done := execute(p, *mockFail)
	p.Version++
	p.LastOp = &OpRecord{Op: "run", At: now(), Scope: stepIDs(p.Steps)}
	if err := savePipeline(*state, p); err != nil {
		return err
	}
	if !done {
		return fmt.Errorf("执行中断，可修复后用 restart 继续")
	}
	fmt.Println("全部步骤执行完成")
	return nil
}

// cmdRestart 失败后重启：先核对资源与前置产物，再重置并续跑。
func cmdRestart(args []string) error {
	fs := flag.NewFlagSet("restart", flag.ContinueOnError)
	state := stateFlag(fs)
	mockFail := fs.String("mock-fail", "", "mock 制造指定步骤失败")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	// 核对资源：当前仍持有占用的 done 步骤合计不得超过容量。
	usage := Resource{}
	for _, s := range p.Steps {
		if s.Status == StatusDone {
			usage.CPU += s.Resources.CPU
			usage.Mem += s.Resources.Mem
		}
		if s.Checkpoint {
			usage = Resource{}
		}
	}
	if usage.CPU > p.Capacity.CPU || usage.Mem > p.Capacity.Mem {
		return fmt.Errorf("资源核对失败：现存占用 cpu=%d mem=%dMB 超出容量", usage.CPU, usage.Mem)
	}
	// 核对前置产物：待重跑步骤的 Consumes 必须由更早的 done 步骤产出，
	// 或由更早且同处重跑集合的步骤在续跑时先行产出。
	willRerun := map[string]bool{}
	for _, s := range p.Steps {
		if s.Status == StatusFailed || s.Status == StatusReleased || s.Status == StatusPending {
			willRerun[s.ID] = true
		}
	}
	var rerun []string
	for i, s := range p.Steps {
		if willRerun[s.ID] {
			rerun = append(rerun, s.ID)
			for _, art := range s.Consumes {
				ok := false
				for j := 0; j < i; j++ {
					prod := p.Steps[j]
					if (prod.Status == StatusDone || willRerun[prod.ID]) && contains(prod.Produces, art) {
						ok = true
						break
					}
				}
				if !ok {
					return fmt.Errorf("前置产物核对失败：%s 需要 %q，但无已完成的生产者", s.ID, art)
				}
			}
		}
	}
	if len(rerun) == 0 {
		fmt.Println("没有需要重跑的步骤")
		return nil
	}
	for _, s := range p.Steps {
		if s.Status == StatusFailed || s.Status == StatusReleased {
			s.Status = StatusPending
		}
	}
	fmt.Printf("核对通过，重跑范围: %s\n", strings.Join(rerun, ", "))
	done := execute(p, *mockFail)
	p.Version++
	p.LastOp = &OpRecord{Op: "restart", At: now(), Scope: rerun}
	if err := savePipeline(*state, p); err != nil {
		return err
	}
	if !done {
		return fmt.Errorf("执行再次中断")
	}
	fmt.Println("全部步骤执行完成")
	return nil
}

// cmdSubmit 幂等提交：内容哈希相同则复用已有提交，不生成并行副本。
func cmdSubmit(args []string) error {
	fs := flag.NewFlagSet("submit", flag.ContinueOnError)
	state := stateFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := loadPipeline(*state)
	if err != nil {
		return err
	}
	if problems := checkSafety(p); len(problems) > 0 {
		for _, prob := range problems {
			fmt.Println("前置条件不满足:", prob)
		}
		return fmt.Errorf("校验未通过，拒绝提交")
	}
	hash := contentHash(p)
	if id, dup := p.Submissions[hash]; dup {
		fmt.Printf("重复提交：内容与 %s 一致，未生成并行副本\n", id)
		return nil
	}
	id := fmt.Sprintf("sub-%d", len(p.Submissions)+1)
	p.Submissions[hash] = id
	p.LastOp = &OpRecord{Op: "submit", At: now(), Scope: []string{id}}
	if err := savePipeline(*state, p); err != nil {
		return err
	}
	fmt.Printf("已提交 %s（版本 %d）\n", id, p.Version)
	return nil
}

func contentHash(p *Pipeline) string {
	payload, _ := json.Marshal(p.Steps)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:16])
}

func stepIDs(steps []*Step) []string {
	ids := make([]string, len(steps))
	for i, s := range steps {
		ids[i] = s.ID
	}
	return ids
}
