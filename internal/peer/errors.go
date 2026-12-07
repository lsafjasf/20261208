package peer

import "errors"

var (
	ErrWorkNotFound       = errors.New("work not found")
	ErrAssignmentNotFound = errors.New("assignment not found")
	ErrReviewNotFound     = errors.New("review not found")
	ErrAssignmentClosed   = errors.New("assignment is no longer active")
	ErrVersionMismatch    = errors.New("confirmed work version does not match current version")
	ErrAnchorMissing      = errors.New("anchor not found in current revision")
	ErrAnchorChanged      = errors.New("anchor content changed, transfer must use current version")
	ErrNoAnchors          = errors.New("no transferable anchors")
	ErrSameReviewer       = errors.New("cannot transfer to the same reviewer")
	ErrInvalidScore       = errors.New("score must be between 1 and 5")
	ErrEmptyReview        = errors.New("review body is empty")
	ErrInvalidFlag        = errors.New("flag kind is empty")
	ErrNoLink             = errors.New("reviewer has no anonymous link for this work round")
	ErrReplyParent        = errors.New("reply parent not found")
)
