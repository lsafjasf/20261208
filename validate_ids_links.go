package decisionchain

import "strings"

func checkUniqueIDs(ds *Dataset, collector *issueCollector) {
	checkUniqueTextIDs("会议", ds.Meetings, func(meeting Meeting) string { return meeting.ID }, collector)
	checkUniqueTextIDs("候选", ds.Candidates, func(c Candidate) string { return c.ID }, collector)
	checkUniqueTextIDs("决定", ds.Decisions, func(d Decision) string { return d.ID }, collector)
	checkUniqueTextIDs("证据", ds.Evidence, func(e Evidence) string { return e.ID }, collector)
	checkUniqueTextIDs("行动", ds.Actions, func(a Action) string { return a.ID }, collector)
	checkUniqueTextIDs("连接", ds.Links, func(l Link) string { return l.ID }, collector)
	checkUniqueTextIDs("人工调整", ds.Adjustments, func(a Adjustment) string { return a.ID }, collector)
	checkUniqueTextIDs("撤销记录", ds.Revocations, func(r Revocation) string { return r.ID }, collector)
	checkUniqueTextIDs("变更", ds.Changes, func(c Change) string { return c.ID }, collector)

	utteranceIDs := map[string]struct{}{}
	for _, meeting := range ds.Meetings {
		checkUniqueTextIDs("会议发言", meeting.Utterances, func(u Utterance) string { return u.ID }, collector)
		for _, utterance := range meeting.Utterances {
			if _, exists := utteranceIDs[utterance.ID]; exists {
				collector.errorf("duplicate_id", "发言中存在重复稳定标识 %s", utterance.ID)
			}
			utteranceIDs[utterance.ID] = struct{}{}
		}
	}
}

func checkUniqueTextIDs[T any](label string, items []T, idOf func(T) string, collector *issueCollector) {
	seen := map[string]struct{}{}
	for _, item := range items {
		id := idOf(item)
		if strings.TrimSpace(id) == "" {
			collector.errorf("missing_id", "%s 中存在缺少 id 的记录", label)
			continue
		}
		if _, exists := seen[id]; exists {
			collector.errorf("duplicate_id", "%s 中存在重复稳定标识 %s", label, id)
		}
		seen[id] = struct{}{}
	}
}

func checkLinks(idx *Index, collector *issueCollector) {
	for _, link := range idx.Dataset.Links {
		if strings.TrimSpace(link.Kind) == "" {
			collector.errorf("link_missing_kind", "连接 %s 缺少关系类型", link.ID)
		}
		if !idx.EntityExists(link.FromType, link.FromID) {
			collector.errorf("broken_link", "连接 %s 的起点 %s:%s 不存在", link.ID, link.FromType, link.FromID)
		}
		if !idx.EntityExists(link.ToType, link.ToID) {
			collector.errorf("broken_link", "连接 %s 的终点 %s:%s 不存在", link.ID, link.ToType, link.ToID)
		}
	}
}
