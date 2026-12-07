package mock_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsafjasf/20261208/internal/mock"
	"github.com/lsafjasf/20261208/internal/rules"
)

func TestMockReproducesBadEncodingAndDuplicatePK(t *testing.T) {
	dir := t.TempDir()
	paths, err := mock.WriteBatch(dir)
	if err != nil {
		t.Fatalf("WriteBatch: %v", err)
	}

	raw, err := os.ReadFile(paths.ImportCSV)
	if err != nil {
		t.Fatalf("read import csv: %v", err)
	}

	// The GBK encoding of 你好 must appear as raw bytes, proving the mock
	// reproduces an abnormal encoding that strict UTF-8 conversion rejects.
	if !bytes.Contains(raw, []byte{0xC4, 0xE3, 0xBA, 0xC3}) {
		t.Fatal("mock import.csv missing raw GBK bytes C4 E3 BA C3")
	}
	if !bytes.Contains(raw, []byte{0xE4, 0xB8, '\n'}) {
		t.Fatal("mock import.csv missing truncated UTF-8 sequence E4 B8 before newline")
	}
	if bytes.Contains(raw, []byte{0xE4, 0xB8, 0xAD}) {
		t.Fatal("truncated sequence unexpectedly contains the complete 中 encoding")
	}

	// Duplicate primary key FB-0001 must occur on two physical lines.
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	count := 0
	var lineNos []int
	for i, line := range lines {
		if strings.HasPrefix(line, "FB-0001,") {
			count++
			lineNos = append(lineNos, i+1) // 1-based physical line incl. header
		}
	}
	if count != 2 {
		t.Fatalf("expected 2 FB-0001 rows, got %d at lines %v", count, lineNos)
	}
	if lineNos[0] != 2 || lineNos[1] != 5 {
		t.Fatalf("unexpected FB-0001 line numbers: %v", lineNos)
	}

	rs, err := rules.LoadFile(paths.RulesJSON)
	if err != nil {
		t.Fatalf("load rules: %v", err)
	}
	if rs.Version != "rules-20261208-v1" {
		t.Fatalf("unexpected rule version %q", rs.Version)
	}

	v2, err := rules.LoadFile(paths.RulesV2JSON)
	if err != nil {
		t.Fatalf("load v2 rules: %v", err)
	}
	if v2.Version != "rules-20261208-v2" {
		t.Fatalf("unexpected v2 version %q", v2.Version)
	}

	if _, err := os.Stat(filepath.Join(dir, mock.FixesFileName)); err != nil {
		t.Fatalf("fixes.csv missing: %v", err)
	}
}

func TestMockDeterministicChecksums(t *testing.T) {
	first := mock.ImportCSVBytes()
	second := mock.ImportCSVBytes()
	if !bytes.Equal(first, second) {
		t.Fatal("mock bytes must be deterministic")
	}
}
