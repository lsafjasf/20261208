package cli

import (
	"flag"
	"fmt"

	"evidenceledger/internal/attachment"
	"evidenceledger/internal/coverage"
	"evidenceledger/internal/review"
	"evidenceledger/internal/seed"
	"evidenceledger/internal/store"
)

const usageText = `证据覆盖台账（仅使用 Go 1.24 标准库）

用法:
  ledger -dir <数据目录> <命令> [参数]

命令:
  init                      初始化种子台账、签核依据与首版附件清单
  evaluate                  评估覆盖状态，结果写入 coverage-report.json
  review                    基于本地 mock 生成评审意见
  replace-attachment        替换附件版本并追加附件清单版本
  signoff                   登记一次负责人签核依据
  manifest                  查看附件清单的全部版本

replace-attachment 参数: -att <附件ID> -version <新版本> -content <内容> -reason <原因>
signoff 参数: -metric <指标ID> -owner <负责人> -decision approved|rejected
              -reason <原因> -basis ev-1,ev-2 -confirmed=true|false
`

// Run 解析命令行并分发到对应子命令。
func Run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usageText)
		return nil
	}

	rootFlags := flag.NewFlagSet("ledger", flag.ContinueOnError)
	dir := rootFlags.String("dir", "data", "JSON 数据目录")
	if err := rootFlags.Parse(args); err != nil {
		return err
	}
	rest := rootFlags.Args()
	if len(rest) == 0 {
		fmt.Print(usageText)
		return nil
	}

	dataStore := store.New(*dir)
	command := rest[0]
	commandArgs := rest[1:]

	switch command {
	case "init":
		return cmdInit(dataStore)
	case "evaluate":
		return cmdEvaluate(dataStore)
	case "review":
		return cmdReview(dataStore)
	case "replace-attachment":
		return cmdReplace(dataStore, commandArgs)
	case "signoff":
		return cmdSignOff(dataStore, commandArgs)
	case "manifest":
		return cmdManifest(dataStore)
	default:
		return fmt.Errorf("未知命令 %q\n\n%s", command, usageText)
	}
}

func cmdInit(dataStore *store.Store) error {
	if err := seed.Write(dataStore, "初始化种子台账"); err != nil {
		return err
	}
	registry, err := dataStore.LoadRegistry()
	if err != nil {
		return err
	}
	if _, err := attachment.NewService(registry, dataStore).SnapshotManifest("初始附件清单"); err != nil {
		return err
	}
	fmt.Println("已初始化台账:", dataStore.RegistryPath())
	fmt.Println("附件清单:", dataStore.AttachmentManifestPath())
	fmt.Println("签核目录:", dataStore.SignOffDir())
	return nil
}

func cmdEvaluate(dataStore *store.Store) error {
	registry, err := dataStore.LoadRegistry()
	if err != nil {
		return err
	}
	report := coverage.Evaluate(registry)
	if err := dataStore.SaveReport(report); err != nil {
		return err
	}
	printReport(report)
	fmt.Println("报告已写入:", dataStore.ReportPath())
	return nil
}

func cmdReview(dataStore *store.Store) error {
	registry, err := dataStore.LoadRegistry()
	if err != nil {
		return err
	}
	report := coverage.Evaluate(registry)
	if err := dataStore.SaveReport(report); err != nil {
		return err
	}
	opinions := review.NewMock().Generate(report)
	for _, opinion := range opinions {
		fmt.Printf("[%s] %s: %s\n", opinion.Verdict, opinion.MetricID, opinion.Message)
	}
	return nil
}
