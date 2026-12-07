package coursecover

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Run executes the CLI and returns the process exit code. It is split
// from main so the command surface is testable in-process.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		usage(stdout)
		return 0
	}

	var err error
	code := 1
	switch args[0] {
	case "matrix":
		code, err = cmdMatrix(args[1:], stdout)
	case "issues":
		code, err = cmdIssues(args[1:], stdout)
	case "compare":
		code, err = cmdCompare(args[1:], stdout)
	case "impact":
		code, err = cmdImpact(args[1:], stdout)
	case "mock":
		code, err = cmdMock(args[1:], stdout)
	case "exempt":
		code, err = cmdExempt(args[1:], stdout)
	case "revise":
		code, err = cmdRevise(args[1:], stdout)
	case "verify":
		code, err = cmdVerify(args[1:], stdout)
	default:
		usage(stderr)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	return code
}

func usage(w io.Writer) {
	fmt.Fprint(w, `coursecover — 课程目标覆盖矩阵（Go 1.24 标准库）

用法:
  coursecover matrix  -dir data [-mode strict|id-only] [-out coverage.json]
      生成覆盖矩阵，逐项列出缺失/多余/冲突与证据状态。
  coursecover issues   -dir data [-json]
      仅输出缺失、多余、冲突三类清单。
  coursecover compare  -dir data [-out comparison.json]
      对比旧的“仅按目标 ID”匹配与严格“ID@版本”匹配，暴露虚假完整。
  coursecover impact   -dir data -activity ACT-07 [-from OBJ-05@v1] [-to OBJ-05@v2] [-out impact.json]
      共享活动多目标引用的联动检查与改指预览（不写数据）。
  coursecover mock candidates -dir data [-out activity-candidates.json]
      本地确定性 mock 为缺口产出活动候选，写入 JSON。
  coursecover exempt add -dir data -objective OBJ-02 -teacher 教师 -reason 说明
      [-version v2] [-issue-kind version-mismatch|evidence-required] [-basis REV-xxx] [-expires 2027-01-20]
      教师标记豁免，写入 exemptions.json；缺口在报告中保留。
  coursecover revise retarget -dir data -activity ACT-07 -from OBJ-05@v1 -to OBJ-05@v2 -basis 修订依据
      修正活动引用标识/版本，并把课程修订依据追加到 revisions.json。
  coursecover revise retire   -dir data -activity ACT-06 -basis 修订依据 [-teacher 教师]
      退役失效活动并记录修订依据。
  coursecover revise adopt    -dir data -candidate CAND-OBJ-05-1 -basis 修订依据 [-teacher 教师]
      采纳本地 mock 候选为正式活动，并记录修订依据。
  coursecover verify   -dir data
      门禁：全部目标有证据覆盖或有效豁免、且无未处理多余/冲突时退出 0，否则退出 1。

数据文件: objectives.json / activities.json / assessments.json /
          exemptions.json / revisions.json / activity-candidates.json
`)
}

type parsedFlags struct {
	values     map[string]string
	positional []string
}

func parseFlags(args []string) parsedFlags {
	pf := parsedFlags{values: map[string]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			pf.positional = append(pf.positional, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		value := ""
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			value = name[eq+1:]
			name = name[:eq]
		} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			value = args[i+1]
			i++
		}
		pf.values[name] = value
	}
	return pf
}

func (f parsedFlags) get(name, def string) string {
	if v, ok := f.values[name]; ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func (f parsedFlags) has(name string) bool {
	_, ok := f.values[name]
	return ok
}

func nowUTC() time.Time { return time.Now() }

func emitJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func loadStore(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "data"
	}
	return Open(dir)
}

func cmdMatrix(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	mode := MatchMode(pf.get("mode", string(ModeStrict)))
	if mode != ModeStrict && mode != ModeIDOnly {
		return 1, fmt.Errorf("未知匹配模式 %q（可选 strict|id-only）", mode)
	}
	report := BuildReport(store.Dataset(), nowUTC(), mode)
	out := pf.get("out", "")
	if out != "" {
		if err := WriteJSONFile(out, report); err != nil {
			return 1, err
		}
		fmt.Fprint(stdout, RenderMatrixText(report))
		fmt.Fprintf(stdout, "\nJSON 报告已写入 %s\n", out)
		return 0, nil
	}
	return 0, emitJSON(stdout, report)
}

func cmdIssues(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	report := BuildReport(store.Dataset(), nowUTC(), ModeStrict)
	if pf.has("json") {
		return 0, emitJSON(stdout, report)
	}
	fmt.Fprint(stdout, RenderIssuesText(report))
	return 0, nil
}

func cmdCompare(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	cmp := Compare(store.Dataset(), nowUTC())
	out := pf.get("out", "")
	if out != "" {
		if err := WriteJSONFile(out, cmp); err != nil {
			return 1, err
		}
		fmt.Fprint(stdout, RenderCompareText(cmp))
		fmt.Fprintf(stdout, "\n对比 JSON 已写入 %s\n", out)
		return 0, nil
	}
	return 0, emitJSON(stdout, cmp)
}

func cmdImpact(args []string, stdout io.Writer) (int, error) {
	pf := parseFlags(args)
	activityID := pf.get("activity", "")
	if activityID == "" {
		return 2, fmt.Errorf("impact 需要 -activity ACT-ID")
	}
	store, err := loadStore(pf.get("dir", "data"))
	if err != nil {
		return 1, err
	}
	ds := store.Dataset()
	var change *RefChange
	from := pf.get("from", "")
	to := pf.get("to", "")
	if to != "" {
		ch := &RefChange{To: ParseKey(to)}
		if from != "" {
			ch.From = ParseKey(from)
		} else {
			act, ok := ds.ActivityByID(activityID)
			if !ok {
				return 1, fmt.Errorf("活动 %q 不存在", activityID)
			}
			for _, r := range act.ObjectiveRefs {
				obj, exists := ds.ObjectiveByID(r.ObjectiveID)
				if exists && !r.Key().Equal(obj.Key()) {
					ch.From = r.Key()
					break
				}
			}
			if ch.From.IsZero() && len(act.ObjectiveRefs) == 1 {
				ch.From = act.ObjectiveRefs[0].Key()
			}
		}
		change = ch
	}
	impact, err := Impact(ds, nowUTC(), activityID, change)
	if err != nil {
		return 1, err
	}
	out := pf.get("out", "")
	if out != "" {
		if err := WriteJSONFile(out, impact); err != nil {
			return 1, err
		}
		fmt.Fprint(stdout, RenderImpactText(impact))
		fmt.Fprintf(stdout, "\n影响分析 JSON 已写入 %s\n", out)
		return 0, nil
	}
	return 0, emitJSON(stdout, impact)
}
