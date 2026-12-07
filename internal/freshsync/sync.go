package freshsync

import (
	"context"
	"fmt"
	"time"
)

type SyncOptions struct {
	EventID   string
	Attempt   int
	Timeout   time.Duration
	StartedAt time.Time
}

func (s *Store) SyncSource(ctx context.Context, fetcher Fetcher, sourceID string, options SyncOptions) SyncReceipt {
	source, ok := s.Sources[sourceID]
	if !ok {
		receipt := newReceipt(options, sourceID, options.StartedAt)
		receipt.Status = ReceiptFailed
		receipt.Error = fmt.Sprintf("unknown source %q", sourceID)
		s.Receipts = append(s.Receipts, receipt)
		return receipt
	}

	receipt := newReceipt(options, sourceID, options.StartedAt)
	if options.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, options.Timeout)
		defer cancel()
	}

	fetchStarted := time.Now()
	result, err := fetcher.Fetch(ctx, sourceID)
	elapsed := time.Since(fetchStarted)
	receipt.DurationMilliseconds = elapsed.Milliseconds()
	receipt.FinishedAt = options.StartedAt.Add(elapsed)
	receipt.TimeoutMilliseconds = options.Timeout.Milliseconds()

	if err != nil {
		receipt.Status = ReceiptFailed
		receipt.Error = err.Error()
		receipt.SnapshotRevision = source.SnapshotRevision
		s.Receipts = append(s.Receipts, receipt)
		return receipt
	}

	payload := result.Payload
	if payload.SourceID != sourceID {
		receipt.Status = ReceiptFailed
		receipt.Error = fmt.Sprintf("fetcher returned source %q for request %q", payload.SourceID, sourceID)
		receipt.SnapshotRevision = source.SnapshotRevision
		s.Receipts = append(s.Receipts, receipt)
		return receipt
	}

	receipt.DelayMilliseconds = result.Delay.Milliseconds()
	merge := mergeSnapshot(source.Snapshot, payload)
	receipt.AddedRecordIDs = merge.Added
	receipt.ChangedRecordIDs = merge.Changed
	receipt.UnchangedRecordIDs = merge.Unchanged
	receipt.PreservedRecordIDs = merge.Preserved

	if payload.Revision > source.SnapshotRevision {
		source.SnapshotRevision = payload.Revision
	}
	if payload.PublishedAt.After(source.LastPublishedAt) {
		source.LastPublishedAt = payload.PublishedAt
	}
	finishedAt := receipt.FinishedAt
	source.LastFetchAt = &finishedAt

	receipt.Status = ReceiptSucceeded
	receipt.SnapshotRevision = source.SnapshotRevision
	s.Receipts = append(s.Receipts, receipt)
	return receipt
}

func newReceipt(options SyncOptions, sourceID string, startedAt time.Time) SyncReceipt {
	return SyncReceipt{
		ID:                 fmt.Sprintf("rcpt_%s_attempt_%d", sourceID, options.Attempt),
		EventID:            options.EventID,
		Attempt:            options.Attempt,
		SourceID:           sourceID,
		StartedAt:          startedAt,
		FinishedAt:         startedAt,
		Mode:               "incremental_upsert",
		AddedRecordIDs:     []string{},
		ChangedRecordIDs:   []string{},
		UnchangedRecordIDs: []string{},
		PreservedRecordIDs: []string{},
	}
}

func (s *Store) MarkRefreshRequired(sourceID string, at time.Time) []string {
	source := s.Sources[sourceID]
	changed := make([]string, 0)
	for _, downstream := range s.SortedDownstreams() {
		if downstream.SourceID != sourceID {
			continue
		}
		if downstream.HeldRevision >= source.SnapshotRevision {
			continue
		}
		downstream.RefreshStatus = RefreshRequired
		downstream.Events = append(downstream.Events, DownstreamEvent{
			At:     at,
			Type:   "refresh_required",
			Detail: fmt.Sprintf("source snapshot revision %d is available; downstream still holds revision %d", source.SnapshotRevision, downstream.HeldRevision),
		})
		changed = append(changed, downstream.ID)
	}
	return changed
}
