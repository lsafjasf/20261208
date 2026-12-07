package synonym

import (
	"path/filepath"
	"testing"
)

func TestNormalizeMergesSynonyms(t *testing.T) {
	dict := New(
		[][]string{{"高血压患者", "原发性高血压成人", "高血压人群"}},
		[][]string{{"随机对照试验", "RCT", "随机双盲对照试验"}},
	)

	objects := []string{"高血压患者", "原发性高血压成人", "高血压人群"}
	for idx, raw := range objects {
		if got := dict.NormalizeObject(raw); got != "高血压患者" {
			t.Fatalf("对象[%d] %q 规范化为 %q，期望 高血压患者", idx, raw, got)
		}
	}
	methods := []string{"RCT", "随机双盲对照试验", "随机对照试验"}
	for idx, raw := range methods {
		if got := dict.NormalizeMethod(raw); got != "随机对照试验" {
			t.Fatalf("方法[%d] %q 规范化为 %q，期望 随机对照试验", idx, raw, got)
		}
	}
}

func TestNormalizeUnknownTermKeptAsIs(t *testing.T) {
	dict := New(nil, [][]string{{"队列研究", "前瞻性队列"}})
	if got := dict.NormalizeObject("罕见病患者"); got != "罕见病患者" {
		t.Fatalf("未登记对象应原样保留，得到 %q", got)
	}
	if got := dict.NormalizeMethod("  前瞻性队列  "); got != "队列研究" {
		t.Fatalf("带空格同义词未命中，得到 %q", got)
	}
}

func TestLoadFile(t *testing.T) {
	dict, err := LoadFile(filepath.Join("..", "..", "testdata", "synonyms.json"))
	if err != nil {
		t.Fatalf("加载同义词典失败: %v", err)
	}
	if got := dict.NormalizeObject("T2DM患者"); got != "2型糖尿病患者" {
		t.Fatalf("T2DM患者 规范化为 %q", got)
	}
	members := dict.MethodSynonyms("随机对照试验")
	if len(members) != 3 {
		t.Fatalf("RCT 同义组成员数 = %d，期望 3", len(members))
	}
}
