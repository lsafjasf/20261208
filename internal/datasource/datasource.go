// Package datasource 提供本地 mock 明细数据。数据中刻意包含只能指向
// 极少数个体的稀少维度组合，用于验证服务端最小样本量检查。
package datasource

import "exportguard/internal/model"

// Person 是一条 mock 人员明细，UID 为合成标识，不含真实个人信息。
type Person struct {
	UID        string
	TenantID   string
	DatasetID  string
	Region     string
	Department string
	JobLevel   string
	City       string
	Salary     float64
}

// DataSource 是服务端聚合的数据来源接口。
type DataSource interface {
	// Aggregate 按给定维度对租户内的明细分组，并对指标求和。
	Aggregate(tenantID, datasetID string, dimensions []string, metric string) ([]model.Group, error)
}

var supportedDimensions = map[string]func(Person) string{
	"region":     func(p Person) string { return p.Region },
	"department": func(p Person) string { return p.Department },
	"job_level":  func(p Person) string { return p.JobLevel },
	"city":       func(p Person) string { return p.City },
}

// SupportedDimensions 返回 mock 数据源支持的维度。
func SupportedDimensions() map[string]bool {
	out := map[string]bool{}
	for dim := range supportedDimensions {
		out[dim] = true
	}
	return out
}
