package ledger

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppendBuildsHashChainAndReopens(t *testing.T) {
	dir := t.TempDir()
	book, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ev1, err := book.Append("bundle_published", "lin-1", map[string]any{"v": 1})
	if err != nil {
		t.Fatal(err)
	}
	ev2, err := book.Append("bundle_published", "lin-1", map[string]any{"v": 2})
	if err != nil {
		t.Fatal(err)
	}
	if ev1.Version != 1 || ev2.Version != 2 {
		t.Fatalf("版本号应递增，实际 %d,%d", ev1.Version, ev2.Version)
	}
	if ev1.RevisionHash == ev2.RevisionHash {
		t.Fatal("不同事件的链上哈希不应相同")
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("重开账本应通过哈希链校验: %v", err)
	}
	if len(reopened.Events()) != 2 {
		t.Fatalf("应重放出 2 条事件，实际 %d", len(reopened.Events()))
	}
}

func TestTamperBreaksHashChain(t *testing.T) {
	dir := t.TempDir()
	book, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.Append("bundle_published", "lin-1", map[string]any{"v": 1}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "events.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)-3] = tampered[len(tampered)-3] ^ 0xFF
	if err := os.WriteFile(path, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("篡改账本后哈希链校验应失败")
	}
}

func TestContentHashDeterministic(t *testing.T) {
	h1, err := ContentHash(map[string]any{"a": 1, "b": "x"})
	if err != nil {
		t.Fatal(err)
	}
	h2, err := ContentHash(map[string]any{"b": "x", "a": 1})
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatal("等价 JSON 负载的内容哈希应一致")
	}
}
