package mockdata

import "metricmigration/internal/lineage"

func callers() []lineage.Caller {
	return []lineage.Caller{
		// 血缘一：三个调用方都仍指向旧指标（含直接、别名、派生路径）。
		{
			ID:       "rpt_gmv_board",
			Kind:     lineage.CallerReport,
			Name:     "经营大盘报表",
			MetricID: "metric_gmv_alias",
			Migrated: false,
		},
		{
			ID:       "cht_gmv_trend",
			Kind:     lineage.CallerChart,
			Name:     "GMV 趋势图",
			MetricID: "metric_gmv_rollup",
			Migrated: false,
		},
		{
			ID:       "job_gmv_sync",
			Kind:     lineage.CallerCronjob,
			Name:     "GMV 夜间同步任务",
			MetricID: "metric_gmv_old",
			Migrated: false,
		},
		// 血缘二：唯一调用方已改指新口径，不再指向旧指标。
		{
			ID:       "rpt_dau_board",
			Kind:     lineage.CallerReport,
			Name:     "活跃日报表",
			MetricID: "metric_dau_new",
			Migrated: true,
		},
	}
}
