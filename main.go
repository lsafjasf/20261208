// litcompare 抽取文献样例交给本地 mock 比对，构建对象/方法/样本/结论对照矩阵，
// 同义维度合并后仍保留冲突单元；未解决冲突只展示分歧，不做均值化。
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"litcompare/internal/matrix"
	"litcompare/internal/mock"
	"litcompare/internal/pipeline"
	"litcompare/internal/synonym"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "run":
		runCmd(os.Args[2:])
	case "serve":
		serveCmd(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知子命令 %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `litcompare — 文献对照矩阵与冲突保留工具

用法:
  litcompare run   [--papers DIR] [--synonyms FILE] [--output DIR] [--mock-addr URL]
  litcompare serve  --synonyms FILE [--addr HOST:PORT]

run 默认在进程内启动本地 mock；指定 --mock-addr 可改用外部 mock 服务。
`)
}

func runCmd(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	paperDir := fs.String("papers", "testdata/papers", "论文 JSON 目录")
	synonymPath := fs.String("synonyms", "testdata/synonyms.json", "同义词典 JSON")
	outDir := fs.String("output", "output", "结果输出目录")
	mockAddr := fs.String("mock-addr", "", "外部 mock 地址；留空则进程内启动 mock")
	_ = fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dict, err := synonym.LoadFile(*synonymPath)
	if err != nil {
		fatal(err)
	}
	addr := *mockAddr
	if addr == "" {
		server, err := mock.Start(dict)
		if err != nil {
			fatal(err)
		}
		defer func() { _ = server.Close() }()
		addr = server.BaseURL()
		slog.Info("进程内 mock 已启动", "addr", addr)
	}

	papers, err := pipeline.LoadPapers(*paperDir)
	if err != nil {
		fatal(err)
	}
	client := mock.NewClient(addr)
	items, resultsByPaper, err := pipeline.Normalize(ctx, client, papers)
	if err != nil {
		fatal(err)
	}
	m := matrix.Build(items)
	reviewPath, err := pipeline.WriteOutputs(*outDir, papers, resultsByPaper, m)
	if err != nil {
		fatal(err)
	}

	conflicts := len(m.ConflictCells())
	slog.Info("对照矩阵构建完成",
		"papers", len(papers), "cells", len(m.Cells), "conflicts", conflicts)
	fmt.Printf("矩阵单元 %d 个，未解决冲突 %d 个\n", len(m.Cells), conflicts)
	fmt.Printf("按论文输出：%s/papers/\n", *outDir)
	fmt.Printf("分歧综述：%s\n", reviewPath)
	if conflicts > 0 {
		fmt.Println("提示：综述仅展示分歧，未对冲突结论取均值或生成一致答案。")
	}
}

func serveCmd(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	synonymPath := fs.String("synonyms", "testdata/synonyms.json", "同义词典 JSON")
	addr := fs.String("addr", "127.0.0.1:8787", "监听地址")
	_ = fs.Parse(args)

	dict, err := synonym.LoadFile(*synonymPath)
	if err != nil {
		fatal(err)
	}
	server, err := mock.StartAt(dict, *addr)
	if err != nil {
		fatal(err)
	}
	slog.Info("mock 服务已启动", "addr", *addr)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	<-ctx.Done()
	stop()
	if err := server.Close(); err != nil {
		slog.Error("关闭 mock 服务失败", "err", err)
	}
}

func fatal(err error) {
	slog.Error("执行失败", "err", err)
	os.Exit(1)
}
