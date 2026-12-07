package pipeline

import (
	"strconv"

	"nlqlineage/internal/ledger"
	"nlqlineage/internal/model"
)

func assembleBundle(coord model.VersionCoord, lineageID string,
	content publishedContent) model.Bundle {
	chosen := content.Candidate
	rr := content.Replay

	queryRef := model.ArtifactRef{ArtifactID: "query-" + chosen.ID, Kind: "query", CandidateID: chosen.ID, Coord: coord}
	tableRef := model.ArtifactRef{ArtifactID: "table-" + chosen.ID, Kind: "table", CandidateID: chosen.ID, Coord: coord}
	chartRef := model.ArtifactRef{ArtifactID: "chart-" + chosen.ID, Kind: "chart", CandidateID: chosen.ID, Coord: coord}
	summaryRef := model.ArtifactRef{ArtifactID: "summary-" + chosen.ID, Kind: "summary", CandidateID: chosen.ID, Coord: coord}

	query := model.QueryArtifact{
		Coord:     coord,
		RequestID: content.RequestID,
		Candidate: chosen,
		Replay:    rr,
		CrossRefs: []model.ArtifactRef{tableRef, chartRef, summaryRef},
	}
	table := model.TableArtifact{
		Coord:       coord,
		QueryRef:    queryRef,
		Explanation: rr.TableExplain,
		Values:      rr.TableValues,
		CrossRefs:   []model.ArtifactRef{queryRef, chartRef, summaryRef},
	}
	chart := model.ChartArtifact{
		Coord:       coord,
		QueryRef:    queryRef,
		Viz:         chosen.Viz,
		Explanation: rr.ChartExplain,
		Values:      rr.ChartValues,
		CrossRefs:   []model.ArtifactRef{queryRef, tableRef, summaryRef},
	}
	summary := model.Summary{
		Coord:              coord,
		RequestID:          content.RequestID,
		Text:               buildSummaryText(content.RequestID, chosen, rr, coord),
		Reconcile:          rr.Reconcile,
		RejectedCandidates: content.Selection.RejectedCandidates,
		CrossRefs:          []model.ArtifactRef{queryRef, tableRef, chartRef},
	}

	return model.Bundle{
		Coord:       coord,
		LineageID:   lineageID,
		RequestID:   content.RequestID,
		Status:      StatusActive,
		Query:       query,
		Table:       table,
		Chart:       chart,
		Summary:     summary,
		Selection:   content.Selection,
		PublishedAt: content.PublishedAt,
	}
}

func reconstructBundle(ev model.Event, content publishedContent) model.Bundle {
	coord, _ := ledger.Coord(ev, map[string]any{"content": content})
	bundle := assembleBundle(coord, ev.LineageID, content)
	bundle.SnapshotPath = snapshotName(coord.Version)
	return bundle
}

func snapshotName(version int) string {
	return "snapshots/v" + strconv.Itoa(version) + ".json"
}
