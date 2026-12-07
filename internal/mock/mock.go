// Package mock generates deterministic local fixture batches that reproduce
// the two hard cases called out by the task: abnormal encoding (raw bytes
// that are not valid UTF-8, including GBK bytes and a truncated multibyte
// sequence) and duplicate primary keys. It also emits the operator repair
// instructions keyed by the original physical line numbers.
package mock

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/lsafjasf/20261208/internal/rules"
)

// DefaultBatchID is the pinned batch id used by the demo and artifacts.
const DefaultBatchID = "batch-20261208-0003"

// File names inside a fixture batch directory.
const (
	ImportFileName  = "import.csv"
	RulesFileName   = "rules.json"
	RulesV2FileName = "rules-v2-dup-reject.json"
	FixesFileName   = "fixes.csv"
	RetryFileName   = "retry.csv"
)

// GBK("你好") = C4 E3 BA C3. These bytes are not valid UTF-8 and must be
// preserved verbatim when encoding conversion fails.
var gbkNiHao = []byte{0xC4, 0xE3, 0xBA, 0xC3}

// Truncated UTF-8 for "中" (E4 B8 AD): only the lead and one continuation
// byte survive before the line ends.
var truncatedZhong = []byte{0xE4, 0xB8}

// Paths reports the files written by WriteBatch.
type Paths struct {
	Dir         string
	ImportCSV   string
	RulesJSON   string
	RulesV2JSON string
	FixesCSV    string
}

// ImportCSVBytes returns the raw import fixture bytes. The bad encoding
// sequences are written as raw bytes, never re-encoded through a string.
func ImportCSVBytes() []byte {
	var b []byte
	b = append(b, "id,name,content\n"...)
	b = append(b, "FB-0001,张三,首次正常反馈内容\n"...)
	b = append(b, "FB-0002,李四,"...)
	b = append(b, gbkNiHao...)
	b = append(b, '\n')
	b = append(b, "FB-0003,王五,第三条正常内容\n"...)
	// Duplicate primary key FB-0001: the earlier FB-0001 is already committed.
	b = append(b, "FB-0001,张三重复,重复主键的第二条记录\n"...)
	b = append(b, "FB-0004,赵六,"...)
	b = append(b, truncatedZhong...)
	b = append(b, '\n')
	b = append(b, "FB-0005,钱七,第五条正常内容\n"...)
	b = append(b, "FB-0006,,姓名缺失的反馈\n"...)
	b = append(b, "FB-0008,只有两列字段\n"...)
	return b
}

// FixesCSVBytes returns repair instructions. The first column references the
// ORIGINAL physical line number (header is line 1). The repaired rows are
// rendered into a brand-new retry.csv with fresh line numbers by repair.Build.
func FixesCSVBytes() []byte {
	var b []byte
	b = append(b, "origin_row,id,name,content\n"...)
	b = append(b, "3,FB-0002,李四,你好（GBK 原始字节已转码为 UTF-8）\n"...)
	b = append(b, "5,FB-0007,张三（去重新主键）,原 FB-0001 重复行已分配新主键\n"...)
	b = append(b, "6,FB-0004,赵六,截断的 UTF-8 字节已补全为：中文\n"...)
	b = append(b, "8,FB-0006,孙八,缺失姓名已补全\n"...)
	b = append(b, "9,FB-0008,吴九,字段列数已补齐为三列\n"...)
	return b
}

// RulesV1 returns the pinned rule set used by the demo batch.
func RulesV1() *rules.RuleSet {
	rs := rules.DefaultV1()
	rs.Description = "批次 20261208-0003 规则 v1：编码异常、重复主键、缺字段、列数错误一律隔离并保留原始字节，修复后仅重试隔离项"
	return rs
}

// RulesV2 returns the stricter rule version that rejects duplicate PKs.
func RulesV2() *rules.RuleSet {
	rs := rules.DefaultV2()
	rs.Description = "批次 20261208-0003 规则 v2：重复主键改为终态拒绝，其余问题仍隔离"
	return rs
}

// WriteBatch writes all fixture files into dir, creating it. It is safe to
// call repeatedly: deterministic content means checksums stay stable.
func WriteBatch(dir string) (*Paths, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	p := &Paths{
		Dir:         dir,
		ImportCSV:   filepath.Join(dir, ImportFileName),
		RulesJSON:   filepath.Join(dir, RulesFileName),
		RulesV2JSON: filepath.Join(dir, RulesV2FileName),
		FixesCSV:    filepath.Join(dir, FixesFileName),
	}
	files := map[string][]byte{
		p.ImportCSV:   ImportCSVBytes(),
		p.FixesCSV:    FixesCSVBytes(),
		p.RulesJSON:   mustJSON(RulesV1()),
		p.RulesV2JSON: mustJSON(RulesV2()),
	}
	for path, data := range files {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func mustJSON(v any) []byte {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}

// ExpectedIsolatedLineNos are the original physical lines the v1 import must
// isolate, in file order.
func ExpectedIsolatedLineNos() []int {
	return []int{3, 5, 6, 8, 9}
}

// ExpectedCommittedPKs are the primary keys committed by the first import.
func ExpectedCommittedPKs() []string {
	return []string{"FB-0001", "FB-0003", "FB-0005"}
}
