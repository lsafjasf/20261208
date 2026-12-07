package pipeline

import (
	"sort"

	"nlqlineage/internal/model"
)

// LineageState 是单个请求血缘在账本事件之上的投影。
type LineageState struct {
	LineageID        string                 `json:"lineage_id"`
	Request          model.Request          `json:"request"`
	Replays          []model.ReplayResult   `json:"replays"`
	Bundles          map[int]model.Bundle   `json:"bundles"`
	BlockedPublishes []model.PublishBlocked `json:"blocked_publishes"`
	Rollbacks        []model.RollbackRecord `json:"rollbacks"`
	ActiveVersion    int                    `json:"active_version"`
}

// ProjectedState 是全部血缘的投影，落盘为 state.json。
type ProjectedState struct {
	Lineages map[string]*LineageState `json:"lineages"`
}

func newProjectedState() *ProjectedState {
	return &ProjectedState{Lineages: map[string]*LineageState{}}
}

func (s *ProjectedState) lineage(id string) *LineageState {
	ls, ok := s.Lineages[id]
	if !ok {
		ls = &LineageState{LineageID: id, Bundles: map[int]model.Bundle{}}
		s.Lineages[id] = ls
	}
	return ls
}

// ActiveBundle 返回当前活跃（未撤回）的整组结果。
func (ls *LineageState) ActiveBundle() (model.Bundle, bool) {
	if ls.ActiveVersion == 0 {
		return model.Bundle{}, false
	}
	b, ok := ls.Bundles[ls.ActiveVersion]
	return b, ok
}

// Versions 返回按版本号排序的全部发布版本。
func (ls *LineageState) Versions() []int {
	versions := make([]int, 0, len(ls.Bundles))
	for v := range ls.Bundles {
		versions = append(versions, v)
	}
	sort.Ints(versions)
	return versions
}

// project 从只追加事件重建状态；任何回退都体现为整组结果的撤回标记。
func project(events []model.Event) *ProjectedState {
	state := newProjectedState()
	for _, ev := range events {
		ls := state.lineage(ev.LineageID)
		switch ev.Type {
		case model.EventRequestIngested:
			ls.Request = decodeAs[model.Request](ev.Payload, "request")
		case model.EventCandidateReplayed:
			ls.Replays = append(ls.Replays, decodeAs[model.ReplayResult](ev.Payload, "replay"))
		case model.EventBundlePublished:
			bundle := reconstructBundle(ev, decodeAs[publishedContent](ev.Payload, "content"))
			ls.Bundles[bundle.Coord.Version] = bundle
			ls.ActiveVersion = bundle.Coord.Version
		case model.EventPublishBlocked:
			ls.BlockedPublishes = append(ls.BlockedPublishes,
				decodeAs[model.PublishBlocked](ev.Payload, "blocked"))
		case model.EventBundleRolledBack:
			record := decodeAs[model.RollbackRecord](ev.Payload, "rollback")
			ls.Rollbacks = append(ls.Rollbacks, record)
			for _, v := range record.WithdrawnVersions {
				if b, ok := ls.Bundles[v]; ok {
					withdrawn := record.RolledBackAt
					b.Status = StatusWithdrawn
					b.WithdrawnAt = &withdrawn
					b.WithdrawReason = record.Reason
					ls.Bundles[v] = b
				}
			}
			ls.ActiveVersion = record.TargetCoord.Version
		}
	}
	return state
}

func decodeAs[T any](payload map[string]any, key string) T {
	var zero T
	raw, ok := payload[key]
	if !ok {
		return zero
	}
	data, err := jsonMarshal(raw)
	if err != nil {
		return zero
	}
	var out T
	if err := jsonUnmarshal(data, &out); err != nil {
		return zero
	}
	return out
}
