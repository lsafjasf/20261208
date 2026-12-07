package datasource

import (
	"fmt"
	"sort"
	"strings"

	"exportguard/internal/model"
)

// MockSource 是纯内存的本地数据源。
type MockSource struct {
	people []Person
}

// NewMock 构造内置 mock 数据，其中包含多个单样本稀少切片：
//   - t-acme / region=west / city=remote-1 只有 1 人
//   - t-acme / department=security / job_level=L4 只有 1 人
//   - t-globex 整个租户只有 2 条明细，任何细分都极易指向个人
func NewMock() *MockSource {
	return &MockSource{people: mockPeople()}
}

func (s *MockSource) Aggregate(tenantID, datasetID string, dimensions []string, metric string) ([]model.Group, error) {
	if len(dimensions) == 0 {
		return nil, fmt.Errorf("at least one dimension is required")
	}
	extractors := make([]func(Person) string, 0, len(dimensions))
	for _, dim := range dimensions {
		ext, ok := supportedDimensions[dim]
		if !ok {
			return nil, fmt.Errorf("unsupported dimension %q", dim)
		}
		extractors = append(extractors, ext)
	}
	if metric != "salary_sum" {
		return nil, fmt.Errorf("unsupported metric %q", metric)
	}

	type acc struct {
		values map[string]string
		count  int
		sum    float64
	}
	groups := map[string]*acc{}
	for _, person := range s.people {
		if person.TenantID != tenantID || person.DatasetID != datasetID {
			continue
		}
		values := map[string]string{}
		keyParts := make([]string, 0, len(dimensions))
		for i, dim := range dimensions {
			value := extractors[i](person)
			values[dim] = value
			keyParts = append(keyParts, dim+"="+value)
		}
		key := strings.Join(keyParts, "|")
		if groups[key] == nil {
			groups[key] = &acc{values: values}
		}
		groups[key].count++
		groups[key].sum += person.Salary
	}

	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	out := make([]model.Group, 0, len(keys))
	for _, key := range keys {
		item := groups[key]
		out = append(out, model.Group{
			TenantID: tenantID,
			Values:   item.values,
			Count:    item.count,
			Value:    item.sum,
		})
	}
	return out, nil
}

func mockPeople() []Person {
	people := []Person{
		// t-acme: east 区域样本充足
		{UID: "u-001", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "engineering", JobLevel: "L2", City: "springfield", Salary: 12000},
		{UID: "u-002", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "engineering", JobLevel: "L3", City: "springfield", Salary: 16000},
		{UID: "u-003", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "engineering", JobLevel: "L3", City: "lakeview", Salary: 15500},
		{UID: "u-004", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "sales", JobLevel: "L2", City: "springfield", Salary: 11000},
		{UID: "u-005", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "sales", JobLevel: "L2", City: "lakeview", Salary: 10800},
		{UID: "u-006", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "sales", JobLevel: "L3", City: "springfield", Salary: 14000},
		// t-acme: north 区域样本充足
		{UID: "u-007", TenantID: "t-acme", DatasetID: "people", Region: "north", Department: "engineering", JobLevel: "L2", City: "fairview", Salary: 12500},
		{UID: "u-008", TenantID: "t-acme", DatasetID: "people", Region: "north", Department: "engineering", JobLevel: "L3", City: "fairview", Salary: 16500},
		{UID: "u-009", TenantID: "t-acme", DatasetID: "people", Region: "north", Department: "sales", JobLevel: "L2", City: "fairview", Salary: 11200},
		{UID: "u-010", TenantID: "t-acme", DatasetID: "people", Region: "north", Department: "sales", JobLevel: "L3", City: "fairview", Salary: 14200},
		// t-acme: 稀少切片——west/remote-1 仅 1 人
		{UID: "u-011", TenantID: "t-acme", DatasetID: "people", Region: "west", Department: "field", JobLevel: "L1", City: "remote-1", Salary: 9000},
		{UID: "u-012", TenantID: "t-acme", DatasetID: "people", Region: "west", Department: "field", JobLevel: "L2", City: "remote-2", Salary: 10000},
		{UID: "u-013", TenantID: "t-acme", DatasetID: "people", Region: "west", Department: "field", JobLevel: "L2", City: "remote-2", Salary: 10100},
		// t-acme: 稀少切片——security/L4 仅 1 人
		{UID: "u-014", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "security", JobLevel: "L4", City: "springfield", Salary: 22000},
		{UID: "u-015", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "security", JobLevel: "L2", City: "springfield", Salary: 13000},
		{UID: "u-016", TenantID: "t-acme", DatasetID: "people", Region: "east", Department: "security", JobLevel: "L2", City: "lakeview", Salary: 12900},
	}

	globex := []Person{
		{UID: "g-001", TenantID: "t-globex", DatasetID: "people", Region: "hq", Department: "ops", JobLevel: "L3", City: "metro-a", Salary: 17000},
		{UID: "g-002", TenantID: "t-globex", DatasetID: "people", Region: "hq", Department: "ops", JobLevel: "L4", City: "metro-b", Salary: 21000},
	}
	return append(people, globex...)
}
