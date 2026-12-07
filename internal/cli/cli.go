// Package cli 提供 decisionledger 的命令行入口。
package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

const usage = `decisionledger — 会议议题版本与结论台账（Go 1.24 标准库）

用法:
  decisionledger demo     [-dir 目录]
  decisionledger status   -dir 目录
  decisionledger report   -dir 目录
  decisionledger lock     -dir 目录 -topic ID -version ID -text 文本 -by 人名 -evidence DISC-1,DISC-2
  decisionledger discuss  -dir 目录 -topic ID -version ID -id DISC-N -participant 人名 -text 文本 -stance support|oppose|proposal|neutral
  decisionledger withdraw -dir 目录 -proposal ID -by 人名 -reason 原因
  decisionledger reopen   -dir 目录 -topic ID -version ID -actor 人名 -reason 原因 -basis 依据 -evidence DISC-1,DISC-2

-dir 默认 artifacts/demo-data。所有记录分别写入 topics.json、meetings.json、
disputes.json、proposals.json、tasks.json、action-changes.json，报告写入 report.json。
`

// Run 执行子命令并返回进程退出码。
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "demo":
		return runDemo(args[1:], stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "lock":
		return runLock(args[1:], stdout, stderr)
	case "discuss":
		return runDiscuss(args[1:], stdout, stderr)
	case "withdraw":
		return runWithdraw(args[1:], stdout, stderr)
	case "reopen":
		return runReopen(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "未知命令 %q\n\n%s", args[0], usage)
		return 2
	}
}

func newFlagSet(name string, stderr io.Writer) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "artifacts/demo-data", "数据目录")
	return fs, dir
}

func splitList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func fail(stderr io.Writer, format string, values ...any) int {
	fmt.Fprintf(stderr, format+"\n", values...)
	return 1
}
