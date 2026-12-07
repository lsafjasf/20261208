package mockengine

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"nlqlineage/internal/model"
)

const epsilon = 1e-9

// Replay 在本地 mock 数据上按候选解释逐一回放，产出表格与图的聚合值。
// 不访问任何外部数据源，仅对请求自带的 rows 做内存聚合。
func Replay(c model.Candidate, rows []model.Row, now time.Time) (model.ReplayResult, error) {
	if err := validate(c); err != nil {
		return model.ReplayResult{}, err
	}
	dim := c.Viz.Dimension
	tableValues, err := aggregate(rows, dim, c.TableExplanation.Operation, c.TableExplanation.Field)
	if err != nil {
		return model.ReplayResult{}, fmt.Errorf("表格口径回放失败: %w", err)
	}
	chartValues, err := aggregate(rows, dim, c.ChartExplanation.Operation, c.ChartExplanation.Field)
	if err != nil {
		return model.ReplayResult{}, fmt.Errorf("图表口径回放失败: %w", err)
	}
	return model.ReplayResult{
		CandidateID:  c.ID,
		TableValues:  tableValues,
		ChartValues:  chartValues,
		TableExplain: c.TableExplanation,
		ChartExplain: c.ChartExplanation,
		Viz:          c.Viz,
		ReplayedAt:   now.UTC(),
	}, nil
}

func validate(c model.Candidate) error {
	if c.ID == "" {
		return fmt.Errorf("候选缺少 id")
	}
	if c.Viz.Dimension == "" {
		return fmt.Errorf("候选 %s 的可视化配置缺少维度", c.ID)
	}
	if c.TableExplanation.Field == "" || c.ChartExplanation.Field == "" {
		return fmt.Errorf("候选 %s 的表格/图解释缺少字段", c.ID)
	}
	return nil
}

func aggregate(rows []model.Row, dim, op, field string) (map[string]float64, error) {
	groups := map[string][]float64{}
	keys := []string{}
	for _, row := range rows {
		keyRaw, ok := row[dim]
		if !ok {
			return nil, fmt.Errorf("数据行缺少维度字段 %q", dim)
		}
		key := formatKey(keyRaw)
		valRaw, ok := row[field]
		if !ok {
			return nil, fmt.Errorf("数据行缺少度量字段 %q", field)
		}
		val, err := toFloat(valRaw)
		if err != nil {
			return nil, fmt.Errorf("字段 %q: %w", field, err)
		}
		if _, seen := groups[key]; !seen {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], val)
	}
	out := make(map[string]float64, len(keys))
	for _, key := range keys {
		v, err := reduce(op, groups[key])
		if err != nil {
			return nil, err
		}
		out[key] = v
	}
	return out, nil
}

func reduce(op string, vals []float64) (float64, error) {
	if len(vals) == 0 {
		return 0, fmt.Errorf("空分组无法执行 %q", op)
	}
	switch op {
	case "sum", "":
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		return sum, nil
	case "count":
		return float64(len(vals)), nil
	case "avg":
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		return sum / float64(len(vals)), nil
	case "min":
		m := vals[0]
		for _, v := range vals[1:] {
			if v < m {
				m = v
			}
		}
		return m, nil
	case "max":
		m := vals[0]
		for _, v := range vals[1:] {
			if v > m {
				m = v
			}
		}
		return m, nil
	default:
		return 0, fmt.Errorf("不支持的聚合操作 %q", op)
	}
}

func toFloat(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case json.Number:
		return n.Float64()
	default:
		return 0, fmt.Errorf("度量值不是数值: %v", v)
	}
}

func formatKey(v any) string {
	switch k := v.(type) {
	case string:
		return k
	case float64:
		if math.Trunc(k) == k {
			return fmt.Sprintf("%d", int64(k))
		}
		return fmt.Sprintf("%g", k)
	default:
		return fmt.Sprintf("%v", v)
	}
}
