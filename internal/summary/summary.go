package summary

import (
	"crypto/sha256"
	"encoding/hex"

	"summaryrank/internal/model"
	"summaryrank/internal/rank"
)

// ParagraphView 是摘要中的一个落盘段落。
type ParagraphView struct {
	Rank          int      `json:"rank"`
	ParagraphID   string   `json:"paragraphId"`
	Title         string   `json:"title"`
	Conclusion    string   `json:"conclusion"`
	MetricIDs     []string `json:"metricIds"`
	Score         float64  `json:"score"`
	ContentSha256 string   `json:"contentSha256"`
	Locked        bool     `json:"locked"`
	PinPosition   bool     `json:"pinPosition,omitempty"`
	LockedBy      string   `json:"lockedBy,omitempty"`
	LockedAt      string   `json:"lockedAt,omitempty"`
	LockReason    string   `json:"lockReason,omitempty"`
	Affected      bool     `json:"affected,omitempty"`
	Reordered     bool     `json:"reordered,omitempty"`
	PreviousRank  int      `json:"previousRank,omitempty"`
	ChangeStatus  string   `json:"changeStatus,omitempty"`
	ChangeNote    string   `json:"changeNote,omitempty"`
}

// Summary 是一轮摘要 JSON。
type Summary struct {
	SchemaVersion   string          `json:"schemaVersion"`
	RoundID         string          `json:"roundId"`
	Title           string          `json:"title"`
	GeneratedAt     string          `json:"generatedAt"`
	SnapshotSha256  string          `json:"snapshotSha256"`
	ProfileID       string          `json:"profileId"`
	Weights         model.Weights   `json:"weights"`
	Paragraphs      []ParagraphView `json:"paragraphs"`
	Ranking         rank.Ranking    `json:"ranking"`
	ExcludedMetrics []rank.Item     `json:"excludedMetrics"`
}

func contentHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func lockMap(locks []model.Lock) map[string]model.Lock {
	out := map[string]model.Lock{}
	for _, l := range locks {
		out[l.ParagraphID] = l
	}
	return out
}

// paragraphScore 取段落关联指标中的最高综合分；无关联指标时为 0。
func paragraphScore(p model.Paragraph, r rank.Ranking) float64 {
	best := 0.0
	for _, id := range p.MetricIDs {
		if score, included := r.ScoreOf(id); included && score > best {
			best = score
		}
	}
	return best
}

type scored struct {
	para  model.Paragraph
	score float64
}

// BuildBackfill 执行“仅重排受影响段落”的回刷装配：
//   - pinPosition 段落固定在上一版槽位；
//   - 未受影响段落保留上一版槽位与文案；
//   - 受影响且非固定的段落，按新得分仅在它们原先占据的槽位集合内重排；
//   - 人工锁定（非固定）段落文案由锁台账覆盖，但仍参与受影响槽位重排。
func BuildBackfill(snap model.Snapshot, r rank.Ranking, generatedAt string,
	prevRank map[string]int, affectedMetricIDs []string,
) Summary {
	locks := lockMap(snap.Locks)
	metricAffected := map[string]bool{}
	for _, id := range affectedMetricIDs {
		metricAffected[id] = true
	}

	// 以输入段落次序建立段落 -> 上一版 0 基槽位。
	slots := make([]scored, len(snap.Paragraphs))
	paraByID := map[string]model.Paragraph{}
	for _, p := range snap.Paragraphs {
		paraByID[p.ID] = p
	}

	pinned := map[string]bool{}
	for _, l := range snap.Locks {
		if l.PinPosition {
			pinned[l.ParagraphID] = true
		}
	}

	// 先放置固定槽位段落。
	used := map[int]bool{}
	var affectedRows []scored
	var fixedRows []scored
	for _, p := range snap.Paragraphs {
		row := scored{para: p, score: paragraphScore(p, r)}
		switch {
		case pinned[p.ID]:
			slot := prevRank[p.ID] - 1
			slots[slot] = row
			used[slot] = true
		case paragraphTouches(p, metricAffected):
			affectedRows = append(affectedRows, row)
		default:
			fixedRows = append(fixedRows, row)
		}
	}

	// 未受影响段落回到各自上一版槽位。
	for _, row := range fixedRows {
		slot := prevRank[row.para.ID] - 1
		slots[slot] = row
		used[slot] = true
	}

	// 受影响段落按新得分降序，填入它们原先占用的空槽位（升序）。
	sortRowsDesc(affectedRows)
	var emptySlots []int
	for i := range slots {
		if !used[i] {
			emptySlots = append(emptySlots, i)
		}
	}
	for i, row := range affectedRows {
		slots[emptySlots[i]] = row
	}

	s := assemble(snap, r, generatedAt, slots, locks)
	annotateBackfill(&s, snap, prevRank, metricAffected, pinned)
	return s
}

func annotateBackfill(s *Summary, snap model.Snapshot, prevRank map[string]int,
	metricAffected, pinned map[string]bool) {
	paraByID := map[string]model.Paragraph{}
	for _, p := range snap.Paragraphs {
		paraByID[p.ID] = p
	}
	for i := range s.Paragraphs {
		v := &s.Paragraphs[i]
		prev := prevRank[v.ParagraphID]
		v.PreviousRank = prev
		touches := paragraphTouches(paraByID[v.ParagraphID], metricAffected)
		v.Affected = touches
		v.Reordered = touches && v.Rank != prev
		switch {
		case pinned[v.ParagraphID]:
			v.ChangeStatus = "position_pinned"
			v.ChangeNote = "人工锁定且固定位置：结论以锁台账为准，不参与受影响槽位重排"
		case touches && v.Locked:
			v.ChangeStatus = "lock_preserved_reordered"
			v.ChangeNote = "人工锁定文案原样保留，按回刷后得分在受影响槽位内移动"
		case touches:
			if v.Rank != prev {
				v.ChangeStatus = "auto_regenerated_reordered"
			} else {
				v.ChangeStatus = "auto_regenerated"
			}
			v.ChangeNote = "受影响自动段落已按新数据重写草稿，并按新得分重排"
		default:
			v.ChangeStatus = "unchanged"
			v.ChangeNote = "关联指标未发生回刷变化，段落文案与位置保持不变"
		}
	}
}

func paragraphTouches(p model.Paragraph, metricAffected map[string]bool) bool {
	for _, id := range p.MetricIDs {
		if metricAffected[id] {
			return true
		}
	}
	return false
}

func sortRowsDesc(rows []scored) {
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].score > rows[i].score {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
}

// Build 依据冻结快照与排序结果装配摘要，应用人工锁与位置固定。
// pinSlots 给出 pinPosition 段落需要固定的 0 基槽位（通常来自上一版名次）；
// 为 nil 时按本轮得分排序名次固定。
func Build(snap model.Snapshot, r rank.Ranking, generatedAt string, pinSlots map[string]int) Summary {
	locks := lockMap(snap.Locks)
	var rows []scored
	for _, p := range snap.Paragraphs {
		rows = append(rows, scored{para: p, score: paragraphScore(p, r)})
	}

	// 稳定排序：得分降序，保持输入次序作为并列兜底。
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].score > rows[i].score {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}

	pinned := map[string]bool{}
	for _, l := range snap.Locks {
		if l.PinPosition {
			pinned[l.ParagraphID] = true
		}
	}

	// 固定槽位优先采用调用方给出的上一版名次（回刷场景），否则按本轮得分名次。
	sortedIndex := map[string]int{}
	for i, row := range rows {
		sortedIndex[row.para.ID] = i
	}
	ordered := make([]scored, len(rows))
	var movable []scored
	for _, row := range rows {
		if pinned[row.para.ID] {
			slot := sortedIndex[row.para.ID]
			if pinSlots != nil {
				if s, ok := pinSlots[row.para.ID]; ok {
					slot = s
				}
			}
			ordered[slot] = row
		} else {
			movable = append(movable, row)
		}
	}
	mi := 0
	for i := range ordered {
		if ordered[i].para.ID == "" {
			ordered[i] = movable[mi]
			mi++
		}
	}
	return assemble(snap, r, generatedAt, ordered, locks)
}

func assemble(snap model.Snapshot, r rank.Ranking, generatedAt string,
	ordered []scored, locks map[string]model.Lock) Summary {
	views := make([]ParagraphView, 0, len(ordered))
	for idx, row := range ordered {
		p := row.para
		conclusion := p.Conclusion
		view := ParagraphView{
			Rank:          idx + 1,
			ParagraphID:   p.ID,
			Title:         p.Title,
			Conclusion:    conclusion,
			MetricIDs:     p.MetricIDs,
			Score:         row.score,
			ContentSha256: contentHash(conclusion),
			Locked:        false,
		}
		if l, ok := locks[p.ID]; ok {
			view.Locked = true
			view.Conclusion = l.Conclusion
			view.ContentSha256 = contentHash(l.Conclusion)
			view.LockedBy = l.LockedBy
			view.LockedAt = l.LockedAt
			view.LockReason = l.Reason
			view.PinPosition = l.PinPosition
		}
		views = append(views, view)
	}

	return Summary{
		SchemaVersion:   "summaryrank.summary/v1",
		RoundID:         snap.RoundID,
		Title:           "管理层指标摘要（多因子排序版）",
		GeneratedAt:     generatedAt,
		SnapshotSha256:  snap.InputCanonicalSha256,
		ProfileID:       snap.WeightProfile.ProfileID,
		Weights:         snap.WeightProfile.Weights,
		Paragraphs:      views,
		Ranking:         r,
		ExcludedMetrics: ensureItems(r.Excluded),
	}
}

func ensureItems(items []rank.Item) []rank.Item {
	if items == nil {
		return []rank.Item{}
	}
	return items
}
