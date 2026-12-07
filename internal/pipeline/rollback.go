package pipeline

import (
	"fmt"
	"time"

	"nlqlineage/internal/model"
)

// Rollback 撤回到指定版本坐标：保留目标版本为活跃点，撤回其后发布的
// 整组关联结果；targetVersion=0 表示撤回全部发布，回到血缘起点。
func (s *Service) Rollback(lineageID string, targetVersion int, reason string) (model.RollbackRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ls, ok := s.state.Lineages[lineageID]
	if !ok {
		return model.RollbackRecord{}, fmt.Errorf("血缘 %s 不存在", lineageID)
	}
	if targetVersion != 0 {
		if _, ok := ls.Bundles[targetVersion]; !ok {
			return model.RollbackRecord{}, fmt.Errorf("版本 v%d 不存在于血缘 %s", targetVersion, lineageID)
		}
	}

	var targetCoord model.VersionCoord
	if targetVersion != 0 {
		targetCoord = ls.Bundles[targetVersion].Coord
	} else {
		targetCoord = model.VersionCoord{LineageID: lineageID, Version: 0}
	}

	var withdrawn []int
	if targetVersion == 0 {
		withdrawn = append(withdrawn, ls.Versions()...)
	} else {
		for _, v := range ls.Versions() {
			if v > targetVersion {
				withdrawn = append(withdrawn, v)
			}
		}
	}

	record := model.RollbackRecord{
		TargetCoord:       targetCoord,
		WithdrawnVersions: withdrawn,
		Reason:            reason,
		RolledBackAt:      time.Now().UTC(),
	}

	if _, err := s.book.Append(model.EventBundleRolledBack, lineageID,
		map[string]any{"rollback": record}); err != nil {
		return model.RollbackRecord{}, err
	}
	if err := s.refresh(); err != nil {
		return model.RollbackRecord{}, fmt.Errorf("回退后刷新状态失败: %w", err)
	}
	return record, nil
}
