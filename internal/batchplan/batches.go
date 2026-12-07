// Package batchplan 提供按迁移批次组织的治理计划 mock。
package batchplan

import "metricmigration/internal/migration"

// Batches 返回按迁移批次组织的治理计划。
func Batches() []migration.Batch {
	return []migration.Batch{
		{
			ID: "batch_20261208_gmv",
			Items: []migration.ItemSpec{
				{
					OldMetricID:         "metric_gmv_old",
					ReplacementMetricID: "metric_gmv_new",
					Confirmer:           "张敏",
					OwnerConfirmed:      true,
					DeactivateRequested: true,
				},
			},
		},
		{
			ID: "batch_20261208_dau",
			Items: []migration.ItemSpec{
				{
					OldMetricID:         "metric_dau_old",
					ReplacementMetricID: "metric_dau_new",
					Confirmer:           "李强",
					OwnerConfirmed:      true,
					DeactivateRequested: true,
				},
			},
		},
	}
}
