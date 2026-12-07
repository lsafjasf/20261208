package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

type ReviewStatus string

const (
	ReviewValid   ReviewStatus = "valid"
	ReviewExpired ReviewStatus = "expired"
)

type AssignmentStatus string

const (
	AssignmentActive      AssignmentStatus = "active"
	AssignmentTransferred AssignmentStatus = "transferred"
)

// Paragraph is one stable anchor inside a work revision. AnchorID survives
// revisions; ContentHash pins the exact text the reviewer actually read.
type Paragraph struct {
	AnchorID    string `json:"anchorId"`
	Index       int    `json:"index"`
	Text        string `json:"text"`
	ContentHash string `json:"contentHash"`
}

func HashText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

type WorkRevision struct {
	WorkID     string      `json:"workId"`
	Version    int         `json:"version"`
	Note       string      `json:"note"`
	Paragraphs []Paragraph `json:"paragraphs"`
	CreatedAt  time.Time   `json:"createdAt"`
}

type Work struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	CurrentVersion int            `json:"currentVersion"`
	Revisions      []WorkRevision `json:"revisions"`
}

func (w Work) Current() (WorkRevision, bool) {
	if len(w.Revisions) == 0 {
		return WorkRevision{}, false
	}
	return w.Revisions[len(w.Revisions)-1], true
}

// AnchorSnapshot records the paragraph identity and exact content a claim was
// attached to. It is also what a transfer carries to its target reviewer.
type AnchorSnapshot struct {
	AnchorID    string `json:"anchorId"`
	Index       int    `json:"index"`
	ContentHash string `json:"contentHash"`
	Text        string `json:"text"`
	Version     int    `json:"version"`
}
