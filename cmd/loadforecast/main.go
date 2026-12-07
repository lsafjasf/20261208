package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"loadforecast/internal/domain"
	"loadforecast/internal/forecast"
	"loadforecast/internal/mock"
	"loadforecast/internal/store"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dataDir := flag.String("data", "data", "JSON 数据目录")
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		usage()
		return fmt.Errorf("缺少子命令")
	}

	abs, err := filepath.Abs(*dataDir)
	if err != nil {
		return err
	}
	st := store.New(abs)
	if err := st.Load(ctx); err != nil {
		return err
	}
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	src := mock.NewSource(base)
	shocks := src.DefaultShocks()
	engine := forecast.NewEngine(st, shocks).
		WithClock(func() time.Time { return base })

	switch args[0] {
	case "demo":
		return runDemo(ctx, engine, src)
	case "shocks":
		return printJSON(src.DefaultShocks())
	case "state":
		return runState(ctx, st, args)
	case "compare":
		return runCompare(ctx, engine, args)
	default:
		usage()
		return fmt.Errorf("未知子命令 %q", args[0])
	}
}

func runState(ctx context.Context, st *store.Store, args []string) error {
	if len(args) < 2 {
		return printJSON(st.Snapshot(ctx))
	}
	versions := st.VersionsOf(ctx, args[1])
	return printJSON(struct {
		Versions  []domain.ForecastVersion `json:"versions"`
		Lineage   []domain.LineageEntry    `json:"lineage"`
		Approvals []domain.ApprovalRecord  `json:"approvals"`
	}{
		Versions:  versions,
		Lineage:   st.LineageOf(ctx, args[1]),
		Approvals: st.ApprovalsOf(ctx, args[1]),
	})
}

func runCompare(ctx context.Context, engine *forecast.Engine, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("用法: compare <version>")
	}
	var version int64
	if _, err := fmt.Sscanf(args[1], "%d", &version); err != nil {
		return fmt.Errorf("版本号非法: %w", err)
	}
	report, err := engine.CompareVersion(ctx, version)
	if err != nil {
		return err
	}
	return printJSON(report)
}

func usage() {
	fmt.Fprintln(os.Stderr, `子命令:
  demo            运行完整生命周期演示并写入 data/ 下 JSON
  shocks          输出本地 mock 负荷冲击
  state [curveId] 输出全部版本，或指定曲线的版本/继承/审批
  compare <ver>   比较指定预测版本（假设）与实际观测`)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
