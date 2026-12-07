// Package mockdata 提供本地构造的两条指标血缘，用于验证别名与派生引用。
package mockdata

import "metricmigration/internal/lineage"

// Registry 返回两条血缘的 mock 数据：
//
// 血缘一（GMV）：旧指标同时被别名和派生指标引用，且仍有报表、图表、
// 定时任务经由这些节点引用旧指标，下线应被阻断。
//
// 血缘二（DAU）：旧指标只有一个别名，全部调用方都已改指替代指标，
// 引用扫描结果为空，允许停用。
func Registry() lineage.Registry {
	return lineage.Registry{
		Metrics: metrics(),
		Edges:   edges(),
		Callers: callers(),
	}
}

func metrics() []lineage.Metric {
	return []lineage.Metric{
		{
			ID:                "metric_gmv_old",
			Name:              "GMV（旧口径）",
			LegacyExplanation: "按支付成功时间统计的成交总额，含未结算订单。",
		},
		{
			ID:                "metric_gmv_alias",
			Name:              "成交总额",
			LegacyExplanation: "metric_gmv_old 的别名，历史看板沿用此名。",
		},
		{
			ID:                "metric_gmv_daily",
			Name:              "GMV 日粒度",
			LegacyExplanation: "由 metric_gmv_old 按天派生的日粒度指标。",
		},
		{
			ID:                "metric_gmv_rollup",
			Name:              "GMV 周汇总",
			LegacyExplanation: "由 metric_gmv_daily 派生的周汇总指标。",
		},
		{
			ID:                "metric_gmv_new",
			Name:              "GMV（新口径）",
			LegacyExplanation: "按结算时间统计的成交总额，剔除未结算订单。",
		},
		{
			ID:                "metric_dau_old",
			Name:              "DAU（旧口径）",
			LegacyExplanation: "按设备去重的日活跃用户数。",
		},
		{
			ID:                "metric_dau_alias",
			Name:              "日活",
			LegacyExplanation: "metric_dau_old 的别名。",
		},
		{
			ID:                "metric_dau_new",
			Name:              "DAU（新口径）",
			LegacyExplanation: "按登录账号去重的日活跃用户数。",
		},
	}
}

func edges() []lineage.Edge {
	return []lineage.Edge{
		// 血缘一：别名 + 两级派生。
		{From: "metric_gmv_alias", To: "metric_gmv_old", Kind: lineage.EdgeAlias},
		{From: "metric_gmv_daily", To: "metric_gmv_old", Kind: lineage.EdgeDerived},
		{From: "metric_gmv_rollup", To: "metric_gmv_daily", Kind: lineage.EdgeDerived},
		// 血缘二：仅别名。
		{From: "metric_dau_alias", To: "metric_dau_old", Kind: lineage.EdgeAlias},
	}
}
