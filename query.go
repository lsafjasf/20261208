package main

import "time"

// Filter 是查询的筛选条件，键值对形式。
// 筛选条件与结果切片绑定：同一条查询的 Filters 决定了它切出的数据子集。
type Filter map[string]string

// Query 描述一次取数。ID 在生成时分配，用于句子槽位回查。
type Query struct {
	ID      string `json:"id"`
	Metric  string `json:"metric"`
	Filters Filter `json:"filters"`
}

// FilterKeys 返回该查询依赖的筛选键，用于按筛选变化定位受影响表述。
func (q Query) FilterKeys() []string {
	keys := make([]string, 0, len(q.Filters))
	for k := range q.Filters {
		keys = append(keys, k)
	}
	return keys
}

// Result 是一次查询的返回。Value 为 nil 表示数据源未返回值，
// 该空白不允许由任何摘要或模型推断填补。
type Result struct {
	Query Query     `json:"query"`
	Value *float64  `json:"value"`
	Rows  int       `json:"rows"`
	At    time.Time `json:"at"`
}

// Source 是取数接口，本地由 mock 实现以造出边界结果。
type Source interface {
	Run(q Query) (Result, error)
}

// Provenance 记录每一次查询及其返回，是结论中每个数字的回查依据。
type Provenance struct {
	entries []Result
	seq     int
}

func NewProvenance() *Provenance { return &Provenance{} }

// NextID 分配查询 ID。
func (p *Provenance) NextID() string {
	p.seq++
	return "q" + itoa(p.seq)
}

// Exec 执行查询并登记溯源记录；数字只能经由这里进入句子。
func (p *Provenance) Exec(src Source, metric string, filters Filter) (Query, Result, error) {
	q := Query{ID: p.NextID(), Metric: metric, Filters: filters}
	r, err := src.Run(q)
	if err != nil {
		return q, Result{}, err
	}
	r.Query = q
	p.entries = append(p.entries, r)
	return q, r, nil
}

// Entries 返回全部溯源记录的副本。
func (p *Provenance) Entries() []Result {
	out := make([]Result, len(p.entries))
	copy(out, p.entries)
	return out
}

// Lookup 按查询 ID 回查执行记录。
func (p *Provenance) Lookup(id string) (Result, bool) {
	for _, e := range p.entries {
		if e.Query.ID == id {
			return e, true
		}
	}
	return Result{}, false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
