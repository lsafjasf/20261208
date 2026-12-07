package coursetrans

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
)

type Kind string

const (
	KindLesson  Kind = "lesson"
	KindExample Kind = "example"
	KindQuiz    Kind = "quiz"
)

type SegmentStatus string

const (
	StatusSynced     SegmentStatus = "synced"
	StatusAffected   SegmentStatus = "affected"
	StatusMismatched SegmentStatus = "mismatched"
)

// Paragraph is one anchored block inside a course-material revision.
type Paragraph struct {
	AnchorID string `json:"anchor_id"`
	Kind     Kind   `json:"kind"`
	Text     string `json:"text"`
}

// CourseMaterial is one immutable revision. The same Version is shared by
// lessons, worked examples and quizzes.
type CourseMaterial struct {
	Version    string      `json:"version"`
	Paragraphs []Paragraph `json:"paragraphs"`
}

// Segment is the translated side linked to a source paragraph through AnchorID.
type Segment struct {
	AnchorID    string        `json:"anchor_id"`
	Version     string        `json:"version"`
	SourceHash  string        `json:"source_hash"`
	Translation string        `json:"translation"`
	Status      SegmentStatus `json:"status"`
}

// SourceHash fingerprints the source text so revisions can be compared.
func SourceHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// AnchorTable keeps the source-to-translation links keyed by paragraph anchor.
type AnchorTable struct {
	segments map[string]*Segment
}

func NewAnchorTable() *AnchorTable {
	return &AnchorTable{segments: make(map[string]*Segment)}
}

func (t *AnchorTable) Put(seg *Segment) {
	t.segments[seg.AnchorID] = seg
}

func (t *AnchorTable) Get(anchorID string) (*Segment, bool) {
	seg, ok := t.segments[anchorID]
	return seg, ok
}

// MarkMismatched flags the translation of a deleted source paragraph.
func (t *AnchorTable) MarkMismatched(anchorID string) bool {
	seg, ok := t.segments[anchorID]
	if !ok {
		return false
	}
	seg.Status = StatusMismatched
	return true
}

func (t *AnchorTable) AnchorIDs() []string {
	ids := make([]string, 0, len(t.segments))
	for id := range t.segments {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (t *AnchorTable) List() []*Segment {
	all := make([]*Segment, 0, len(t.segments))
	for _, seg := range t.segments {
		all = append(all, seg)
	}
	slices.SortFunc(all, func(a, b *Segment) int {
		return slices.Compare([]string{a.AnchorID}, []string{b.AnchorID})
	})
	return all
}
