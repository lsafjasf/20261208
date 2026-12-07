package mock

import (
	"time"

	"emergencyroute/internal/domain"
)

const (
	SourceRegistry = "mock://registry/emergency-resources"
	SourceFeed     = "mock://feed/local-congestion"
)

// BaseTime 是场景内固定的起始时间，避免演示依赖墙上时钟。
func BaseTime() time.Time {
	return time.Date(2026, 12, 8, 8, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

// Resources 返回本地 mock 的应急资源，地点、容量、更新时间都带 Source。
func Resources(now time.Time) []domain.Resource {
	return []domain.Resource{
		{
			ID: "R1", Name: "城北体育馆避难所", Location: "D",
			Capacity: 200, CapacityConfirmed: true,
			UpdatedAt: now.Add(-10 * time.Minute), Source: SourceRegistry,
		},
		{
			ID: "R2", Name: "城东仓库", Location: "E",
			Capacity: 300, CapacityConfirmed: false,
			UpdatedAt: now.Add(-5 * time.Minute), Source: SourceRegistry,
		},
		{
			ID: "R3", Name: "城南小广场", Location: "F",
			Capacity: 60, CapacityConfirmed: true,
			UpdatedAt: now.Add(-8 * time.Minute), Source: SourceRegistry,
		},
		{
			ID: "R4", Name: "远郊会展中心", Location: "G",
			Capacity: 500, CapacityConfirmed: true,
			UpdatedAt: now.Add(-90 * time.Minute), Source: SourceRegistry,
		},
		{
			ID: "R5", Name: "城西旧厂房", Location: "H",
			Capacity: 400, CapacityConfirmed: true,
			UpdatedAt: now.Add(-6 * time.Minute), Source: SourceRegistry,
		},
	}
}

func edge(id, from, to string, weight float64, level domain.CongestionLevel, at time.Time) domain.Edge {
	return domain.Edge{
		ID: id, From: from, To: to, BaseWeight: weight,
		Congestion: level, Source: SourceFeed, UpdatedAt: at,
	}
}

// EdgesAt 按时刻返回本地 mock 拥堵快照，事件全部在本地构造，无外部路况调用。
func EdgesAt(now time.Time) []domain.Edge {
	edges := []domain.Edge{
		edge("eAB", "A", "B", 5, domain.CongestionFree, now),
		edge("eBA", "B", "A", 5, domain.CongestionFree, now),
		edge("eAC", "A", "C", 3, domain.CongestionLight, now),
		edge("eCA", "C", "A", 3, domain.CongestionLight, now),
		edge("eBD", "B", "D", 2, domain.CongestionFree, now),
		edge("eDB", "D", "B", 2, domain.CongestionFree, now),
		edge("eBE", "B", "E", 2, domain.CongestionFree, now),
		edge("eEB", "E", "B", 2, domain.CongestionFree, now),
		edge("eCD", "C", "D", 4, domain.CongestionHeavy, now),
		edge("eDC", "D", "C", 4, domain.CongestionHeavy, now),
		edge("eDF", "D", "F", 3, domain.CongestionLight, now),
		edge("eFD", "F", "D", 3, domain.CongestionLight, now),
		edge("eDG", "D", "G", 6, domain.CongestionLight, now),
		edge("eGD", "G", "D", 6, domain.CongestionLight, now),
		edge("eFH", "F", "H", 2, domain.CongestionFree, now),
		edge("eHF", "H", "F", 2, domain.CongestionFree, now),
	}

	blockStart := BaseTime().Add(20 * time.Minute)
	reopenAt := BaseTime().Add(40 * time.Minute)
	switch {
	case !now.Before(blockStart) && now.Before(reopenAt):
		edges = setCongestion(edges, "eBD", domain.CongestionBlocked, now)
		edges = setCongestion(edges, "eDB", domain.CongestionBlocked, now)
		edges = setCongestion(edges, "eBE", domain.CongestionBlocked, now)
	case now.Equal(reopenAt):
		edges = setCongestion(edges, "eBD", domain.CongestionFree, now)
		edges = setCongestion(edges, "eDB", domain.CongestionFree, now)
		edges = setCongestion(edges, "eBE", domain.CongestionFree, now)
		edges = setCongestion(edges, "eCD", domain.CongestionLight, now)
		edges = setCongestion(edges, "eDC", domain.CongestionLight, now)
	}
	return edges
}

func setCongestion(edges []domain.Edge, id string, level domain.CongestionLevel, at time.Time) []domain.Edge {
	for i := range edges {
		if edges[i].ID == id {
			edges[i].Congestion = level
			edges[i].UpdatedAt = at
		}
	}
	return edges
}
