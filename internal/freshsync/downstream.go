package freshsync

import (
	"fmt"
	"time"
)

func NewDownstreamState(
	id string,
	name string,
	kind DownstreamKind,
	sourceID string,
	heldAt time.Time,
	heldRevision int64,
	heldRecordVersions map[string]int64,
) *DownstreamState {
	versions := make(map[string]int64, len(heldRecordVersions))
	for recordID, version := range heldRecordVersions {
		versions[recordID] = version
	}
	return &DownstreamState{
		ID:                 id,
		Name:               name,
		Kind:               kind,
		SourceID:           sourceID,
		HeldRevision:       heldRevision,
		HeldAt:             heldAt,
		HeldRecordVersions: versions,
		RefreshStatus:      RefreshConfirmed,
		Events:             make([]DownstreamEvent, 0),
	}
}

func (s *Store) Downstream(id string) (*DownstreamState, error) {
	downstream, ok := s.Downstreams[id]
	if !ok {
		return nil, fmt.Errorf("downstream object %q is not registered", id)
	}
	return downstream, nil
}

func (s *Store) ScheduleRefresh(id string, at time.Time, delay time.Duration) (*DownstreamState, error) {
	downstream, err := s.Downstream(id)
	if err != nil {
		return nil, err
	}

	scheduledAt := at.Add(delay)
	downstream.RefreshStatus = RefreshScheduled
	downstream.ScheduledAt = &scheduledAt
	downstream.Events = append(downstream.Events, DownstreamEvent{
		At:     at,
		Type:   "refresh_scheduled",
		Detail: fmt.Sprintf("refresh delayed by %s and due at %s; scheduling does not complete synchronization", delay, scheduledAt.Format(time.RFC3339)),
	})
	return downstream, nil
}

func (s *Store) ExecuteRefresh(id string, at time.Time, receiptID string) (*DownstreamState, error) {
	downstream, err := s.Downstream(id)
	if err != nil {
		return nil, err
	}
	source, ok := s.Sources[downstream.SourceID]
	if !ok {
		return nil, fmt.Errorf("downstream %q references unknown source %q", id, downstream.SourceID)
	}
	if downstream.RefreshStatus == RefreshScheduled && downstream.ScheduledAt != nil && at.Before(*downstream.ScheduledAt) {
		return nil, fmt.Errorf(
			"downstream %q scheduled refresh is not due until %s",
			id, downstream.ScheduledAt.Format(time.RFC3339),
		)
	}

	downstream.HeldRevision = source.SnapshotRevision
	downstream.HeldAt = at
	downstream.HeldRecordVersions = recordVersions(source.Snapshot)
	refreshedAt := at
	downstream.LastRefreshAt = &refreshedAt
	downstream.LastReceiptID = receiptID
	downstream.RefreshStatus = RefreshDelivered
	downstream.ScheduledAt = nil
	downstream.Events = append(downstream.Events, DownstreamEvent{
		At:     at,
		Type:   "refresh_delivered",
		Detail: fmt.Sprintf("copied source snapshot revision %d to downstream", source.SnapshotRevision),
	})
	return downstream, nil
}

func (s *Store) ConfirmRefresh(
	id string,
	at time.Time,
	operator string,
	receiptID string,
	note string,
) (Confirmation, error) {
	downstream, err := s.Downstream(id)
	if err != nil {
		return Confirmation{}, err
	}
	source := s.Sources[downstream.SourceID]
	if downstream.RefreshStatus != RefreshDelivered {
		return Confirmation{}, fmt.Errorf(
			"downstream %q must receive the refreshed copy before confirmation; current status is %q",
			id, downstream.RefreshStatus,
		)
	}
	if downstream.HeldRevision != source.SnapshotRevision {
		return Confirmation{}, fmt.Errorf(
			"downstream %q holds revision %d but source snapshot is %d",
			id, downstream.HeldRevision, source.SnapshotRevision,
		)
	}

	fromRevision := int64(0)
	if downstream.Confirmation != nil {
		fromRevision = downstream.Confirmation.ToRevision
	}
	confirmation := Confirmation{
		ID:                 fmt.Sprintf("conf_%s_%03d", id, len(s.Confirmations)+1),
		DownstreamID:       id,
		SourceID:           downstream.SourceID,
		ConfirmedAt:        at,
		Operator:           operator,
		ReceiptID:          receiptID,
		FromRevision:       fromRevision,
		ToRevision:         downstream.HeldRevision,
		HeldRecordVersions: recordVersions(source.Snapshot),
		Note:               note,
	}
	downstream.Confirmation = &confirmation
	downstream.RefreshStatus = RefreshConfirmed
	downstream.Events = append(downstream.Events, DownstreamEvent{
		At:     at,
		Type:   "refresh_confirmed",
		Detail: fmt.Sprintf("confirmed revision %d by %s", confirmation.ToRevision, operator),
	})
	s.Confirmations = append(s.Confirmations, confirmation)
	return confirmation, nil
}
