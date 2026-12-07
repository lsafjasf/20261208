package main

import (
	"fmt"
	"time"
)

// Record 是 mock 数据集里的一行。
type Record struct {
	Region  string
	Channel string
	Amount  float64
}

// MockSource 是本地 mock 数据源，负责造出边界结果：
// 空结果集（未返回值）、真实的 0、以及大数，便于验证取数纪律。
type MockSource struct {
	records []Record
	now     func() time.Time
}

func NewMockSource(records []Record) *MockSource {
	return &MockSource{records: records, now: time.Now}
}

// DefaultMock 返回内置边界数据集：
//   - region=west 无任何记录，查询将返回空（Value=nil）
//   - channel=offline 的记录金额合计恰为 0（真实返回值，区别于空）
//   - channel=online 含一笔大数
func DefaultMock() *MockSource {
	return NewMockSource([]Record{
		{Region: "east", Channel: "online", Amount: 1200000.5},
		{Region: "east", Channel: "online", Amount: 340.25},
		{Region: "east", Channel: "offline", Amount: 500},
		{Region: "east", Channel: "offline", Amount: -500},
		{Region: "north", Channel: "online", Amount: 88},
	})
}

func (m *MockSource) match(f Filter) []Record {
	var out []Record
	for _, r := range m.records {
		ok := true
		for k, v := range f {
			switch k {
			case "region":
				ok = ok && r.Region == v
			case "channel":
				ok = ok && r.Channel == v
			default:
				ok = false
			}
		}
		if ok {
			out = append(out, r)
		}
	}
	return out
}

// Run 执行查询。空结果集一律返回 Value=nil（未返回值），
// 只有真实命中数据时才给出数字。
func (m *MockSource) Run(q Query) (Result, error) {
	rows := m.match(q.Filters)
	res := Result{Query: q, Rows: len(rows), At: m.now()}
	if len(rows) == 0 {
		return res, nil
	}
	switch q.Metric {
	case "sum_amount":
		var sum float64
		for _, r := range rows {
			sum += r.Amount
		}
		res.Value = &sum
	case "count":
		n := float64(len(rows))
		res.Value = &n
	case "max_amount":
		max := rows[0].Amount
		for _, r := range rows[1:] {
			if r.Amount > max {
				max = r.Amount
			}
		}
		res.Value = &max
	default:
		return Result{}, fmt.Errorf("unknown metric %q", q.Metric)
	}
	return res, nil
}
