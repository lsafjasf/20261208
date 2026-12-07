package domain

import "time"

type Assignment struct {
	ID             string           `json:"id"`
	WorkID         string           `json:"workId"`
	ReviewerID     string           `json:"reviewerId"`
	LinkID         string           `json:"linkId"`
	AnonymousAs    string           `json:"anonymousAs"`
	Round          int              `json:"round"`
	CreatedVersion int              `json:"createdVersion"`
	CurrentVersion int              `json:"currentVersion"`
	Anchors        []AnchorSnapshot `json:"anchors"`
	StaleAnchorIDs []string         `json:"staleAnchorIds,omitempty"`
	Status         AssignmentStatus `json:"status"`
	CreatedAt      time.Time        `json:"createdAt"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}

type Reply struct {
	ID          string    `json:"id"`
	ReviewID    string    `json:"reviewId"`
	ParentID    string    `json:"parentId,omitempty"`
	ReviewerID  string    `json:"reviewerId"`
	AnonymousAs string    `json:"anonymousAs"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Flag struct {
	ID          string    `json:"id"`
	ReviewID    string    `json:"reviewId"`
	ReviewerID  string    `json:"reviewerId"`
	AnonymousAs string    `json:"anonymousAs"`
	Kind        string    `json:"kind"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ExpiryDecision struct {
	ReviewID     string    `json:"reviewId"`
	AssignmentID string    `json:"assignmentId"`
	WorkID       string    `json:"workId"`
	AnchorID     string    `json:"anchorId"`
	FromVersion  int       `json:"fromVersion"`
	ToVersion    int       `json:"toVersion"`
	Decision     string    `json:"decision"` // valid | expired
	Reason       string    `json:"reason"`   // anchor_unchanged | content_changed | paragraph_removed
	OldHash      string    `json:"oldHash"`
	NewHash      string    `json:"newHash,omitempty"`
	CheckedAt    time.Time `json:"checkedAt"`
}

type ExpiryInfo struct {
	Reason    string    `json:"reason"`
	AtVersion int       `json:"atVersion"`
	CheckedAt time.Time `json:"checkedAt"`
}

type Review struct {
	ID                 string         `json:"id"`
	AssignmentID       string         `json:"assignmentId"`
	WorkID             string         `json:"workId"`
	ReviewerID         string         `json:"reviewerId"`
	LinkID             string         `json:"linkId"`
	AnonymousAs        string         `json:"anonymousAs"`
	Anchor             AnchorSnapshot `json:"anchor"`
	Body               string         `json:"body"`
	Score              int            `json:"score"`
	Status             ReviewStatus   `json:"status"`
	Revision           int            `json:"revision"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
	LastCheckedVersion int            `json:"lastCheckedVersion"`
	LastCheckedAt      *time.Time     `json:"lastCheckedAt,omitempty"`
	Expiry             *ExpiryInfo    `json:"expiry,omitempty"`
	Replies            []Reply        `json:"replies,omitempty"`
	Flags              []Flag         `json:"flags,omitempty"`
}

type Transfer struct {
	ID                  string           `json:"id"`
	WorkID              string           `json:"workId"`
	Status              string           `json:"status"` // confirmed | rejected
	Reason              string           `json:"reason,omitempty"`
	FromAssignmentID    string           `json:"fromAssignmentId"`
	FromReviewerID      string           `json:"fromReviewerId"`
	FromAnonymousAs     string           `json:"fromAnonymousAs"`
	ToAssignmentID      string           `json:"toAssignmentId"`
	ToReviewerID        string           `json:"toReviewerId"`
	ToAnonymousAs       string           `json:"toAnonymousAs"`
	ConfirmedVersion    int              `json:"confirmedVersion"`
	CurrentVersion      int              `json:"currentVersion"`
	Anchors             []AnchorSnapshot `json:"anchors"`
	DroppedAnchorIDs    []string         `json:"droppedAnchorIds,omitempty"`
	ReanchoredAnchorIDs []string         `json:"reanchoredAnchorIds,omitempty"`
	DetachedReviewIDs   []string         `json:"detachedReviewIds,omitempty"`
	CreatedAt           time.Time        `json:"createdAt"`
}

type AnonymousLink struct {
	ID          string    `json:"id"`
	WorkID      string    `json:"workId"`
	Round       int       `json:"round"`
	ReviewerID  string    `json:"reviewerId"`
	AnonymousAs string    `json:"anonymousAs"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ScoreRecord struct {
	ID               string    `json:"id"`
	AssignmentID     string    `json:"assignmentId"`
	WorkID           string    `json:"workId"`
	ReviewerID       string    `json:"reviewerId"`
	AnonymousAs      string    `json:"anonymousAs"`
	WorkVersion      int       `json:"workVersion"`
	Revision         int       `json:"revision"`
	Score            float64   `json:"score"`
	CountedReviewIDs []string  `json:"countedReviewIds"`
	ExpiredReviewIDs []string  `json:"expiredReviewIds"`
	Counted          bool      `json:"counted"`
	Reason           string    `json:"reason"`
	At               time.Time `json:"at"`
}

type Event struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail"`
}
