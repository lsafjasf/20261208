package pipeline

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"nlqlineage/internal/ledger"
	"nlqlineage/internal/model"
)

func (s *Service) buildBundle(ls *LineageState, chosen model.Candidate,
	rr model.ReplayResult, selection model.Selection, now time.Time) (model.Bundle, error) {

	content := publishedContent{
		LineageID:   ls.LineageID,
		RequestID:   ls.Request.ID,
		Candidate:   chosen,
		Replay:      rr,
		Selection:   selection,
		PublishedAt: now,
	}
	publishEv, err := s.book.Append(model.EventBundlePublished, ls.LineageID,
		map[string]any{"content": content})
	if err != nil {
		return model.Bundle{}, err
	}
	coord, err := ledger.Coord(publishEv, map[string]any{"content": content})
	if err != nil {
		return model.Bundle{}, err
	}
	bundle := assembleBundle(coord, ls.LineageID, content)
	bundle.Summary.Text = buildSummaryText(ls.Request.Text, chosen, rr, coord)
	return bundle, nil
}

func buildSummaryText(requestText string, chosen model.Candidate,
	rr model.ReplayResult, coord model.VersionCoord) string {
	keys := make([]string, 0, len(rr.TableValues))
	for k := range rr.TableValues {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%g", k, rr.TableValues[k]))
	}
	return fmt.Sprintf(
		"请求「%s」采用候选 %s（%s）；表格与图统一口径 %s(%s)，逐键数值一致：%s。可视化配置 %s/%s/%s 与查询版本 v%d（事件 %d）绑定。",
		requestText, chosen.ID, chosen.Rationale,
		rr.TableExplain.Operation, rr.TableExplain.Field,
		strings.Join(parts, "，"),
		chosen.Viz.ChartType, chosen.Viz.Dimension, chosen.Viz.Measure,
		coord.Version, coord.EventIndex,
	)
}
