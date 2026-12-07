// Package synonym 维护不同文献中描述同一维度的同义词分组，
// 规范化时保留每个分组内的原始写法，避免同义维度被当成不同条件。
package synonym

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Dictionary 按维度保存同义词分组，组内第一个词作为规范名。
type Dictionary struct {
	objects groups
	methods groups
}

type groups struct {
	canonicalOf map[string]string
	membersOf   map[string][]string
	order       []string
}

type dictFile struct {
	Objects [][]string `json:"objects"`
	Methods [][]string `json:"methods"`
}

// LoadFile 从 JSON 文件读取同义词分组。
func LoadFile(path string) (*Dictionary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取同义词典 %s: %w", path, err)
	}
	var raw dictFile
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("解析同义词典 %s: %w", path, err)
	}
	return New(raw.Objects, raw.Methods), nil
}

// New 用原始分组构造词典，调用方主要用于测试。
func New(objectGroups, methodGroups [][]string) *Dictionary {
	return &Dictionary{
		objects: buildGroups(objectGroups),
		methods: buildGroups(methodGroups),
	}
}

func buildGroups(sets [][]string) groups {
	g := groups{
		canonicalOf: make(map[string]string),
		membersOf:   make(map[string][]string),
	}
	for _, set := range sets {
		if len(set) == 0 {
			continue
		}
		canonical := strings.TrimSpace(set[0])
		members := make([]string, 0, len(set))
		for _, term := range set {
			term = strings.TrimSpace(term)
			if term == "" {
				continue
			}
			members = append(members, term)
			g.canonicalOf[term] = canonical
		}
		g.membersOf[canonical] = members
		g.order = append(g.order, canonical)
	}
	return g
}

// NormalizeObject 规范化研究对象维度。
func (d *Dictionary) NormalizeObject(raw string) string {
	return normalize(d.objects, raw)
}

// NormalizeMethod 规范化研究方法维度。
func (d *Dictionary) NormalizeMethod(raw string) string {
	return normalize(d.methods, raw)
}

// ObjectSynonyms 返回规范对象名对应的全部同义写法。
func (d *Dictionary) ObjectSynonyms(canonical string) []string {
	return append([]string(nil), d.objects.membersOf[canonical]...)
}

// MethodSynonyms 返回规范方法名对应的全部同义写法。
func (d *Dictionary) MethodSynonyms(canonical string) []string {
	return append([]string(nil), d.methods.membersOf[canonical]...)
}

func normalize(g groups, raw string) string {
	term := strings.TrimSpace(raw)
	if canonical, ok := g.canonicalOf[term]; ok {
		return canonical
	}
	lower := strings.ToLower(term)
	for original, canonical := range g.canonicalOf {
		if strings.ToLower(original) == lower {
			return canonical
		}
	}
	return term
}
