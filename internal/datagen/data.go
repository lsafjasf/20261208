package datagen

import (
	"math/rand/v2"
)

// Record 是一条训练数据记录。真实样本与合成记录共用同一结构，
// SourceID/DerivedFrom 用于保留血缘，便于清除真实样本后追溯派生内容。
type Record struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	DerivedFrom string `json:"derivedFrom,omitempty"`
	City        string `json:"city"`
	Category    string `json:"category"`
	Age         int    `json:"age"`
	Phone       string `json:"phone,omitempty"`
	Email       string `json:"email,omitempty"`
	Note        string `json:"note,omitempty"`
}

// Batch 是一次合成产出的候选批次。
type Batch struct {
	ID        string   `json:"id"`
	Purpose   string   `json:"purpose"`
	Recipient string   `json:"recipient"`
	Records   []Record `json:"records"`
}

var (
	cities = []string{"北京", "上海", "广州", "深圳", "杭州"}
	cats   = []string{"A", "B", "C"}
)

// RealSamples 构造本地 mock 真实样本。全部数据为虚构内容，
// 使用固定种子的确定性生成器，保证每次运行结果可复现。
func RealSamples() []Record {
	rng := rand.New(rand.NewPCG(20261208, 42))
	out := make([]Record, 0, 12)
	for i := range 12 {
		age := 22 + rng.IntN(38)
		city := cities[rng.IntN(len(cities))]
		cat := cats[i%3]
		out = append(out, Record{
			ID:       "real-" + itoa(i+1, 3),
			Source:   "real",
			City:     city,
			Category: cat,
			Age:      age,
			Phone:    mobileAt(i),
			Email:    "user" + itoa(i+1, 2) + "@example.test",
			Note:     "真实样本备注 " + city + " 分组" + cat,
		})
	}
	return out
}

func mobileAt(i int) string {
	prefixes := []string{"138", "139", "137", "150", "188", "199"}
	p := prefixes[i%len(prefixes)]
	n := 10000000 + i*7919
	return p + itoa(n, 8)
}

func itoa(n, width int) string {
	digits := []byte{}
	if n == 0 {
		digits = []byte{'0'}
	}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	for len(digits) < width {
		digits = append([]byte{'0'}, digits...)
	}
	return string(digits)
}
