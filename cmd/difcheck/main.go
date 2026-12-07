// difcheck：题目群体差异（DIF）分析工具，仅依赖 Go 1.24 标准库。
package main

import (
	"flag"
	"fmt"
	"os"
)

type paths struct {
	dataDir   string
	outputDir string
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	rest := os.Args[2:]

	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	dataDir := fs.String("data", "data", "JSON 配置目录")
	outDir := fs.String("out", "output", "结果输出目录")

	var err error
	switch cmd {
	case "generate":
		fs.Parse(rest)
		err = runGenerate(paths{*dataDir, *outDir})
	case "analyze":
		fs.Parse(rest)
		err = runAnalyze(paths{*dataDir, *outDir})
	case "revise":
		itemID := fs.String("item", "", "题目 ID（必填）")
		newVersion := fs.String("version", "", "新版本号（必填）")
		reason := fs.String("reason", "", "修订原因（必填）")
		textZH := fs.String("text-zh", "", "新版中文题干（可选）")
		textEN := fs.String("text-en", "", "新版英文题干（可选）")
		fs.Parse(rest)
		err = runRevise(paths{*dataDir, *outDir}, *itemID, *newVersion, *reason, *textZH, *textEN)
	case "note":
		itemID := fs.String("item", "", "题目 ID（必填）")
		version := fs.String("version", "", "题目版本（必填）")
		teacher := fs.String("teacher", "", "教师姓名（必填）")
		conclusion := fs.String("conclusion", "", "结论，如 translation_bias / curriculum_bias / no_item_flaw（必填）")
		note := fs.String("note", "", "教师说明正文（必填）")
		fs.Parse(rest)
		err = runNote(paths{*dataDir, *outDir}, *itemID, *version, *teacher, *conclusion, *note)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法: difcheck <generate|analyze|revise|note> [flags]")
	fmt.Fprintln(os.Stderr, "  generate  生成本地 mock 分组样本")
	fmt.Fprintln(os.Stderr, "  analyze   执行群体差异分析并保留各版本历史结果")
	fmt.Fprintln(os.Stderr, "  revise    修订题目，旧统计重新评估并保留历史")
	fmt.Fprintln(os.Stderr, "  note      为可疑题目版本补充教师说明")
}
