package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"nlqlineage/internal/cli"
	"nlqlineage/internal/httpapi"
	"nlqlineage/internal/pipeline"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("缺少子命令")
	}
	switch args[0] {
	case "demo":
		fs := flag.NewFlagSet("demo", flag.ContinueOnError)
		dataDir := fs.String("data", "data", "账本与快照目录")
		requestPath := fs.String("request", "artifacts/demo-request.json", "请求 fixture 路径")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return cli.RunDemo(context.Background(), *dataDir, *requestPath)
	case "serve":
		fs := flag.NewFlagSet("serve", flag.ContinueOnError)
		addr := fs.String("addr", ":8080", "监听地址")
		dataDir := fs.String("data", "data", "账本与快照目录")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return serve(*addr, *dataDir)
	case "lineage":
		fs := flag.NewFlagSet("lineage", flag.ContinueOnError)
		dataDir := fs.String("data", "data", "账本与快照目录")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return cli.ShowLineages(*dataDir)
	default:
		usage()
		return fmt.Errorf("未知子命令 %q", args[0])
	}
}

func serve(addr, dataDir string) error {
	svc, err := pipeline.OpenService(dataDir)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewServer(svc).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Println("监听", addr, "数据目录", dataDir)
	return server.ListenAndServe()
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法: nlqlineage <demo|serve|lineage> [flags]")
}
