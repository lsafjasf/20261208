package freshsync

import (
	"fmt"
	"time"
)

type SourceReport struct {
	ID                        string       `json:"id"`
	Name                      string       `json:"name"`
	Kind                      string       `json:"kind"`
	FreshnessThresholdSeconds int64        `json:"freshnessThresholdSeconds"`
	LastPublishedAt           time.Time    `json:"lastPublishedAt"`
	AgeSeconds                int64        `json:"ageSeconds"`
	Status                    SourceStatus `json:"status"`
	Stale                     bool         `json:"stale"`
	Reasons                   []string     `json:"reasons"`
	SnapshotRevision          int64        `json:"snapshotRevision"`
	RecordCount               int          `json:"recordCount"`
}

type DownstreamReport struct {
	ID                      string         `json:"id"`
	Name                    string         `json:"name"`
	Kind                    DownstreamKind `json:"kind"`
	SourceID                string         `json:"sourceId"`
	HeldRevision            int64          `json:"heldRevision"`
	CurrentSnapshotRevision int64          `json:"currentSnapshotRevision"`
	HeldAt                  time.Time      `json:"heldAt"`
	ReplicaAgeSeconds       int64          `json:"replicaAgeSeconds"`
	Stale                   bool           `json:"stale"`
	Reasons                 []string       `json:"reasons"`
	RefreshStatus           RefreshStatus  `json:"refreshStatus"`
	RefreshScheduledAt      *time.Time     `json:"refreshScheduledAt,omitempty"`
	Confirmed               bool           `json:"confirmed"`
	ConfirmationID          string         `json:"confirmationId,omitempty"`
	SyncComplete            bool           `json:"syncComplete"`
}

type ReportSummary struct {
	GeneratedAt              time.Time `json:"generatedAt"`
	Phase                    string    `json:"phase"`
	SourceCount              int       `json:"sourceCount"`
	StaleSourceCount         int       `json:"staleSourceCount"`
	DownstreamCount          int       `json:"downstreamCount"`
	StaleDownstreamCount     int       `json:"staleDownstreamCount"`
	ConfirmedDownstreamCount int       `json:"confirmedDownstreamCount"`
	CompleteDownstreamCount  int       `json:"completeDownstreamCount"`
	AwaitingDownstreamCount  int       `json:"awaitingDownstreamCount"`
	AllSourcesHealthy        bool      `json:"allSourcesHealthy"`
	OverallSyncComplete      bool      `json:"overallSyncComplete"`
}

type Report struct {
	GeneratedAt       time.Time          `json:"generatedAt"`
	Phase             string             `json:"phase"`
	Sources           []SourceReport     `json:"sources"`
	DownstreamObjects []DownstreamReport `json:"downstreamObjects"`
	Summary           ReportSummary      `json:"summary"`
}

func Evaluate(store *Store, at time.Time, phase string) Report {
	report := Report{
		GeneratedAt:       at,
		Phase:             phase,
		Sources:           make([]SourceReport, 0, len(store.Sources)),
		DownstreamObjects: make([]DownstreamReport, 0, len(store.Downstreams)),
	}

	sourceReports := make(map[string]SourceReport, len(store.Sources))
	for _, source := range store.SortedSources() {
		age := at.Sub(source.LastPublishedAt)
		stale := age >= source.Spec.Threshold()
		status := SourceHealthy
		reasons := make([]string, 0)
		if stale {
			status = SourceStale
			reasons = append(reasons, fmt.Sprintf(
				"来源最后发布于 %s，已过期 %s，达到新鲜度阈值 %s",
				source.LastPublishedAt.Format(time.RFC3339), age.Round(time.Second), source.Spec.Threshold(),
			))
		}
		item := SourceReport{
			ID:                        source.Spec.ID,
			Name:                      source.Spec.Name,
			Kind:                      source.Spec.Kind,
			FreshnessThresholdSeconds: source.Spec.ThresholdSeconds,
			LastPublishedAt:           source.LastPublishedAt,
			AgeSeconds:                int64(age.Seconds()),
			Status:                    status,
			Stale:                     stale,
			Reasons:                   reasons,
			SnapshotRevision:          source.SnapshotRevision,
			RecordCount:               len(source.Snapshot),
		}
		sourceReports[source.Spec.ID] = item
		report.Sources = append(report.Sources, item)
	}

	for _, downstream := range store.SortedDownstreams() {
		source := store.Sources[downstream.SourceID]
		sourceReport := sourceReports[downstream.SourceID]
		replicaAge := at.Sub(downstream.HeldAt)
		reasons := make([]string, 0)
		stale := false

		if sourceReport.Stale {
			stale = true
			reasons = append(reasons, fmt.Sprintf(
				"依赖来源 %s 已触发新鲜度阈值；该来源变慢会同时污染图表、问答和定时任务",
				downstream.SourceID,
			))
		}
		if downstream.HeldRevision < source.SnapshotRevision {
			stale = true
			reasons = append(reasons, fmt.Sprintf(
				"下游仍持有 revision %d，来源快照已到 revision %d",
				downstream.HeldRevision, source.SnapshotRevision,
			))
		}
		if replicaAge >= source.Spec.Threshold() {
			stale = true
			reasons = append(reasons, fmt.Sprintf(
				"下游副本已保持 %s 未刷新，达到来源新鲜度阈值 %s",
				replicaAge.Round(time.Second), source.Spec.Threshold(),
			))
		}
		if downstream.RefreshStatus == RefreshScheduled {
			stale = true
			reasons = append(reasons, "刷新仅被延迟调度；未执行刷新和逐一确认前，不能计为同步完成")
		}
		if downstream.RefreshStatus == RefreshRequired {
			reasons = append(reasons, "来源已有新快照，等待该下游逐一刷新确认")
		}
		if downstream.RefreshStatus == RefreshDelivered {
			reasons = append(reasons, "新副本已投递，但尚未完成该下游的确认")
		}

		currentConfirmation := downstream.Confirmation != nil &&
			downstream.Confirmation.ToRevision == source.SnapshotRevision
		confirmed := downstream.RefreshStatus == RefreshConfirmed && currentConfirmation
		complete := confirmed && !stale
		confirmationID := ""
		if downstream.Confirmation != nil {
			confirmationID = downstream.Confirmation.ID
		}

		report.DownstreamObjects = append(report.DownstreamObjects, DownstreamReport{
			ID:                      downstream.ID,
			Name:                    downstream.Name,
			Kind:                    downstream.Kind,
			SourceID:                downstream.SourceID,
			HeldRevision:            downstream.HeldRevision,
			CurrentSnapshotRevision: source.SnapshotRevision,
			HeldAt:                  downstream.HeldAt,
			ReplicaAgeSeconds:       int64(replicaAge.Seconds()),
			Stale:                   stale,
			Reasons:                 reasons,
			RefreshStatus:           downstream.RefreshStatus,
			RefreshScheduledAt:      downstream.ScheduledAt,
			Confirmed:               confirmed,
			ConfirmationID:          confirmationID,
			SyncComplete:            complete,
		})
	}

	report.Summary = buildSummary(at, phase, report)
	return report
}

func buildSummary(at time.Time, phase string, report Report) ReportSummary {
	summary := ReportSummary{
		GeneratedAt:         at,
		Phase:               phase,
		SourceCount:         len(report.Sources),
		DownstreamCount:     len(report.DownstreamObjects),
		AllSourcesHealthy:   true,
		OverallSyncComplete: len(report.DownstreamObjects) > 0,
	}
	for _, source := range report.Sources {
		if source.Stale {
			summary.StaleSourceCount++
			summary.AllSourcesHealthy = false
		}
	}
	for _, downstream := range report.DownstreamObjects {
		if downstream.Stale {
			summary.StaleDownstreamCount++
		}
		if downstream.Confirmed {
			summary.ConfirmedDownstreamCount++
		}
		if downstream.SyncComplete {
			summary.CompleteDownstreamCount++
		} else {
			summary.AwaitingDownstreamCount++
			summary.OverallSyncComplete = false
		}
	}
	return summary
}
