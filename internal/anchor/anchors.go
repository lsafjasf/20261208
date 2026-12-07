package anchor

import (
	"sort"

	"peerreview/internal/domain"
)

type Change struct {
	AnchorID string `json:"anchorId"`
	Kind     string `json:"kind"` // unchanged | modified | added | removed
	OldHash  string `json:"oldHash,omitempty"`
	NewHash  string `json:"newHash,omitempty"`
	OldText  string `json:"oldText,omitempty"`
	NewText  string `json:"newText,omitempty"`
}

func Index(revision domain.WorkRevision) map[string]domain.Paragraph {
	out := make(map[string]domain.Paragraph, len(revision.Paragraphs))
	for _, p := range revision.Paragraphs {
		out[p.AnchorID] = p
	}
	return out
}

func Snapshot(revision domain.WorkRevision, anchorIDs []string) []domain.AnchorSnapshot {
	index := Index(revision)
	out := make([]domain.AnchorSnapshot, 0, len(anchorIDs))
	for _, id := range anchorIDs {
		if p, ok := index[id]; ok {
			out = append(out, SnapshotOf(p, revision.Version))
		}
	}
	return out
}

func SnapshotOf(p domain.Paragraph, version int) domain.AnchorSnapshot {
	return domain.AnchorSnapshot{
		AnchorID:    p.AnchorID,
		Index:       p.Index,
		ContentHash: p.ContentHash,
		Text:        p.Text,
		Version:     version,
	}
}

func ReviewSnapshot(revision domain.WorkRevision, anchorID string) (domain.AnchorSnapshot, bool) {
	p, ok := Index(revision)[anchorID]
	if !ok {
		return domain.AnchorSnapshot{}, false
	}
	return SnapshotOf(p, revision.Version), true
}

// Stale reports which assignment anchors no longer match the current revision.
// An unchanged paragraph keeps its claim even when the work version advances.
func Stale(anchors []domain.AnchorSnapshot, current domain.WorkRevision) []string {
	index := Index(current)
	stale := make([]string, 0)
	for _, claim := range anchors {
		p, ok := index[claim.AnchorID]
		if !ok || p.ContentHash != claim.ContentHash {
			stale = append(stale, claim.AnchorID)
		}
	}
	sort.Strings(stale)
	return stale
}

func Diff(oldRev, newRev domain.WorkRevision) []Change {
	oldIndex := Index(oldRev)
	onIndex := Index(newRev)
	ids := make(map[string]struct{}, len(oldIndex)+len(onIndex))
	for id := range oldIndex {
		ids[id] = struct{}{}
	}
	for id := range onIndex {
		ids[id] = struct{}{}
	}

	changes := make([]Change, 0, len(ids))
	for id := range ids {
		oldP, inOld := oldIndex[id]
		newP, inNew := onIndex[id]
		switch {
		case !inOld:
			changes = append(changes, Change{
				AnchorID: id, Kind: "added", NewHash: newP.ContentHash, NewText: newP.Text,
			})
		case !inNew:
			changes = append(changes, Change{
				AnchorID: id, Kind: "removed", OldHash: oldP.ContentHash, OldText: oldP.Text,
			})
		case oldP.ContentHash != newP.ContentHash:
			changes = append(changes, Change{
				AnchorID: id, Kind: "modified",
				OldHash: oldP.ContentHash, NewHash: newP.ContentHash,
				OldText: oldP.Text, NewText: newP.Text,
			})
		default:
			changes = append(changes, Change{
				AnchorID: id, Kind: "unchanged",
				OldHash: oldP.ContentHash, NewHash: newP.ContentHash,
				OldText: oldP.Text, NewText: newP.Text,
			})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].AnchorID < changes[j].AnchorID
	})
	return changes
}

func ValidateSnapshots(anchors []domain.AnchorSnapshot, current domain.WorkRevision) []string {
	index := Index(current)
	problems := make([]string, 0)
	for _, claim := range anchors {
		p, ok := index[claim.AnchorID]
		if !ok {
			problems = append(problems, claim.AnchorID+":missing")
			continue
		}
		if p.ContentHash != claim.ContentHash {
			problems = append(problems, claim.AnchorID+":content_changed")
		}
	}
	sort.Strings(problems)
	return problems
}
