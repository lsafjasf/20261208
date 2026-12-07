package decisionchain

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

const DefaultDataDir = "artifacts/demo-data"

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		usage(stdout)
		return 0
	}

	var code int
	var err error
	switch args[0] {
	case "validate":
		code, err = cmdValidate(args[1:], stdout)
	case "report":
		code, err = cmdReport(args[1:], stdout)
	case "mock":
		code, err = cmdMock(args[1:], stdout)
	case "impact":
		code, err = cmdImpact(args[1:], stdout)
	case "minutes":
		code, err = cmdMinutes(args[1:], stdout)
	case "adjust":
		code, err = cmdAdjust(args[1:], stdout)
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
	fmt.Fprint(w, `decisionchain — 会议决定、行动与证据依赖链（Go 1.24 标准库）

用法:
  decisionchain validate [-dir artifacts/demo-data] [-out validation.json] [-json]
      校验 JSON 引用、明确确认、证据连接、重叠发言和撤销传播。
  decisionchain report   [-dir artifacts/demo-data] [-out report.json]
      按决定依赖链组装报告；不带 -out 时向 stdout 输出 JSON。
  decisionchain mock overlap [-dir artifacts/demo-data] [-out overlap-drill.json]
      运行本地确定性重叠发言 mock 演练，不联网、不随机、不合并发言。
  decisionchain impact   [-dir artifacts/demo-data] [-decision DEC-ID | -revocation REV-ID] [-out impact.json]
      沿依赖图重算撤销影响，并与 JSON 中登记的处置清单核对。
  decisionchain minutes  [-dir artifacts/demo-data] [-out meeting-minutes.md]
      生成按依赖链组织的中文会议纪要 Markdown。
  decisionchain adjust action [-dir D] -action ACT-ID -field dueAt|dueBasis -value 新值
      -actor 操作人 -reason 原因 -basis 依据 [-evidence EV-ID] [-id ADJ-ID] [-at RFC3339]
      追加人工调整、变更和行动历史；可选追加截止依据证据连接，并原子写回 JSON。
  decisionchain help
`)
}

type parsedFlags struct {
	values     map[string]string
	positional []string
}

func parseFlags(args []string) parsedFlags {
	parsed := parsedFlags{values: map[string]string{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			parsed.positional = append(parsed.positional, arg)
			continue
		}
		name := strings.TrimLeft(arg, "-")
		value := ""
		if equals := strings.IndexByte(name, '='); equals >= 0 {
			value = name[equals+1:]
			name = name[:equals]
		} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			value = args[i+1]
			i++
		}
		parsed.values[name] = value
	}
	return parsed
}

func (flags parsedFlags) get(name, fallback string) string {
	if value := strings.TrimSpace(flags.values[name]); value != "" {
		return value
	}
	return fallback
}

func (flags parsedFlags) has(name string) bool {
	_, ok := flags.values[name]
	return ok
}

func loadDataset(flags parsedFlags) (*Dataset, error) {
	dir := flags.get("dir", DefaultDataDir)
	return LoadDir(dir)
}

func emitJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func currentTime() time.Time { return time.Now() }
