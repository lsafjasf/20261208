package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"evidencepack/internal/evidencepack"
)

func buildCmd(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	storeDir := fs.String("store", "", "证据包存储目录")
	version := fs.String("version", "", "数据版本")
	missingCSV := fs.String("missing", "", "模拟缺失的证据类型，逗号分隔")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *version == "" {
		return fmt.Errorf("缺少 -version 参数")
	}
	missing, err := parseKindList(*missingCSV)
	if err != nil {
		return err
	}
	store, err := openStore(*storeDir)
	if err != nil {
		return err
	}
	pkg, err := evidencepack.Build(evidencepack.NewMockSource(*version, missing...), time.Now())
	if err != nil {
		return err
	}
	if err := store.Save(pkg); err != nil {
		return err
	}
	printPackageSummary(pkg)
	return nil
}

func exportCmd(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	storeDir := fs.String("store", "", "证据包存储目录")
	pkgID := fs.String("package", "", "证据包 ID")
	includeCSV := fs.String("include", "", "选择性导出的证据类型，逗号分隔")
	if err := fs.Parse(args); err != nil {
		return err
	}
	store, err := openStore(*storeDir)
	if err != nil {
		return err
	}
	pkg, err := store.Get(*pkgID)
	if err != nil {
		return err
	}
	include, err := parseKindList(*includeCSV)
	if err != nil {
		return err
	}
	record, err := store.Export(pkg, include, time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("导出完成: %s\n", record.ExportID)
	fmt.Printf("压缩包: %s\n", record.ZipPath)
	printGaps(record.Gaps)
	return nil
}

func supplementCmd(args []string) error {
	fs := flag.NewFlagSet("supplement", flag.ContinueOnError)
	storeDir := fs.String("store", "", "证据包存储目录")
	pkgID := fs.String("package", "", "原证据包 ID")
	kindRaw := fs.String("kind", "", "补件证据类型")
	artID := fs.String("id", "", "补件 ID")
	title := fs.String("title", "", "补件标题")
	filePath := fs.String("file", "", "补件内容文件路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	kind := evidencepack.Kind(*kindRaw)
	if !kind.Valid() {
		return fmt.Errorf("未知证据类型 %q", *kindRaw)
	}
	content, err := os.ReadFile(*filePath)
	if err != nil {
		return err
	}
	store, err := openStore(*storeDir)
	if err != nil {
		return err
	}
	art := evidencepack.Artifact{
		Kind:     kind,
		ID:       *artID,
		Title:    *title,
		Content:  content,
		Metadata: map[string]string{"source": "cli-supplement"},
	}
	rec, err := store.Supplement(*pkgID, art, time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("补包已记录: %s（原包 %s 的检查结果未改写）\n", rec.SupplementID, rec.PackageID)
	fmt.Printf("补件存储: %s\n", rec.StoredPath)
	return nil
}

func grantCmd(args []string) error {
	fs := flag.NewFlagSet("grant", flag.ContinueOnError)
	storeDir := fs.String("store", "", "证据包存储目录")
	pkgID := fs.String("package", "", "证据包 ID")
	grantee := fs.String("grantee", "", "被授权方")
	role := fs.String("role", "viewer", "角色: viewer 或 auditor")
	hours := fs.Int("hours", 0, "授权有效小时数，0 表示长期有效")
	if err := fs.Parse(args); err != nil {
		return err
	}
	store, err := openStore(*storeDir)
	if err != nil {
		return err
	}
	now := time.Now()
	var expires time.Time
	if *hours > 0 {
		expires = now.Add(time.Duration(*hours) * time.Hour)
	}
	grant, err := store.GrantAccess(*pkgID, *grantee, *role, now, expires)
	if err != nil {
		return err
	}
	fmt.Printf("授权已写入 JSON 台账: %s -> %s（%s）\n", grant.Grantee, grant.PackageID, grant.Role)
	return nil
}

func printPackageSummary(pkg *evidencepack.Package) {
	fmt.Printf("证据包: %s（数据版本 %s）\n", pkg.ID, pkg.DataVersion)
	if pkg.Complete {
		fmt.Println("完整性: 完整（查询/图表/样本/模型版本齐全）")
	} else {
		fmt.Println("完整性: 不完整")
		printGaps(pkg.Gaps)
	}
	fmt.Printf("查询复现清单: %d 份，已随包生成 query_manifest.json\n", len(pkg.QueryRepro))
}

func printGaps(gaps []evidencepack.GapItem) {
	if len(gaps) == 0 {
		fmt.Println("缺口清单: 无")
		return
	}
	fmt.Printf("缺口清单（共 %d 项）:\n", len(gaps))
	for _, gap := range gaps {
		fmt.Printf("  - %s(%s): %s\n", gap.Name, gap.Kind, gap.Reason)
	}
}
