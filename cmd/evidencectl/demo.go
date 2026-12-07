package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"evidencepack/internal/evidencepack"
)

// demo runs the full lifecycle against a local mock that is missing a sample,
// then updates the data to prove a new package is created without overwriting.
func demo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	storeDir := fs.String("store", "./evidencedata", "证据包存储目录")
	if err := fs.Parse(args); err != nil {
		return err
	}
	store, err := evidencepack.OpenStore(*storeDir)
	if err != nil {
		return err
	}
	now := time.Now()

	fmt.Println("== 1. 用本地 mock 构建证据包（模拟缺失：样本） ==")
	first, err := evidencepack.Build(
		evidencepack.NewMockSource("data-2026-12-01", evidencepack.KindSample), now)
	if err != nil {
		return err
	}
	if err := store.Save(first); err != nil {
		return err
	}
	printPackageSummary(first)

	fmt.Println("\n== 2. 选择性导出（仅查询+图表），缺口清单随包生成 ==")
	exportRec, err := store.Export(first,
		[]evidencepack.Kind{evidencepack.KindQuery, evidencepack.KindChart}, now)
	if err != nil {
		return err
	}
	fmt.Printf("导出 ID: %s\n压缩包: %s\n", exportRec.ExportID, exportRec.ZipPath)
	printGaps(exportRec.Gaps)

	fmt.Println("\n== 3. 对原包做快照，然后补样本并写入访问授权 ==")
	before, err := evidencepack.Snapshot(filepath.Join(store.Root(), "packages", first.ID))
	if err != nil {
		return err
	}
	supplement := evidencepack.Artifact{
		Kind:    evidencepack.KindSample,
		ID:      "data-2026-12-01-sample-late",
		Title:   "补送样本（1000 行）",
		Content: []byte("sample: 1000 rows, delivered after package build"),
		Metadata: map[string]string{
			"data_version": "data-2026-12-01",
			"source":       "local-mock",
		},
	}
	suppRec, err := store.Supplement(first.ID, supplement, now)
	if err != nil {
		return err
	}
	grant, err := store.GrantAccess(first.ID, "reviewer@example.com", "auditor", now, time.Time{})
	if err != nil {
		return err
	}
	after, err := evidencepack.Snapshot(filepath.Join(store.Root(), "packages", first.ID))
	if err != nil {
		return err
	}
	fmt.Printf("补件: %s -> %s\n授权: %s 角色 %s\n", suppRec.SupplementID, suppRec.StoredPath,
		grant.Grantee, grant.Role)
	if snapshotsEqual(before, after) {
		fmt.Println("校验: 原证据包目录逐文件哈希一致，补包/授权未改写原包状态")
	} else {
		return fmt.Errorf("原证据包被改写")
	}

	fmt.Println("\n== 4. 数据更新后构建新包，旧包保留且不被覆盖 ==")
	updated, err := evidencepack.Build(evidencepack.NewMockSource("data-2026-12-08"), now)
	if err != nil {
		return err
	}
	if err := store.Save(updated); err != nil {
		return err
	}
	printPackageSummary(updated)
	if !store.Has(first.ID) {
		return fmt.Errorf("旧包丢失")
	}
	fmt.Printf("校验: 旧包 %s 与新包 %s 并存\n", first.ID, updated.ID)

	fmt.Println("\n== 5. 重复保存旧包应被拒绝 ==")
	if err := store.Save(first); err != nil {
		fmt.Printf("符合预期，拒绝覆盖: %v\n", err)
	} else {
		return fmt.Errorf("覆盖旧包未被拒绝")
	}

	fmt.Println("\n台账文件:")
	for _, name := range []string{"ledgers/supplements.json", "ledgers/authorizations.json"} {
		fmt.Printf("  - %s\n", filepath.Join(store.Root(), filepath.FromSlash(name)))
	}
	fmt.Println("\n演示完成。")
	return nil
}

func snapshotsEqual(a, b map[string]evidencepack.FileEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for path, entry := range a {
		if other, ok := b[path]; !ok || other != entry {
			return false
		}
	}
	return true
}
