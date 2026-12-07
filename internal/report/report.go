// Package report builds interview summaries and consistency/conflict views
// from fragments sharing the same topic-person-time evidence chain.
package report

import (
	"context"
	"sort"
	"time"

	"evidencechain/internal/domain"
	"evidencechain/internal/pipeline"
)

// SummaryItem keeps the active machine text together with the manual excerpt
// and its lock state. Manual excerpts survive every re-transcription run.
type SummaryItem struct {
	FragmentID      string  `json:"fragment_id"`
	Topic           string  `json:"topic"`
	Person          string  `json:"person"`
	Time            string  `json:"time"`
	ActiveText      string  `json:"active_text"`
	Confidence      float64 `json:"confidence"`
	HasPending      bool    `json:"has_pending"`
	ManualExcerpt   string  `json:"manual_excerpt,omitempty"`
	ManualViewpoint string  `json:"manual_viewpoint,omitempty"`
	ExcerptLocked   bool    `json:"excerpt_locked"`
}

// Summary is a point-in-time interview overview.
type Summary struct {
	InterviewID string        `json:"interview_id"`
	GeneratedAt time.Time     `json:"generated_at"`
	Items       []SummaryItem `json:"items"`
}

// BuildSummary renders fragments into a stable, span-ordered summary.
func BuildSummary(interviewID string, fragments []domain.Fragment, now time.Time) Summary {
	out := Summary{InterviewID: interviewID, GeneratedAt: now}
	for _, f := range fragments {
		item := SummaryItem{
			FragmentID: f.ID,
			Topic:      f.Anchor.Topic,
			Person:     f.Anchor.Person,
			Time:       f.Anchor.Time.Format(time.RFC3339),
			HasPending: f.Pending != nil,
		}
		if f.Machine != nil {
			item.ActiveText = f.Machine.Text
			item.Confidence = f.Machine.Confidence
		}
		if f.Human != nil {
			item.ManualExcerpt = f.Human.Text
			item.ManualViewpoint = f.Human.Viewpoint
			item.ExcerptLocked = f.Human.Locked
		}
		out.Items = append(out.Items, item)
	}
	return out
}

// ChainGroup is one evidence chain with the fragments claiming on it.
type ChainGroup struct {
	Topic       string   `json:"topic"`
	Person      string   `json:"person"`
	Time        string   `json:"time"`
	FragmentIDs []string `json:"fragment_ids"`
	Claims      []string `json:"claims"`
	Consistent  bool     `json:"consistent"`
}

// ConsistencyReport partitions evidence chains into consistent and conflict
// groups based on normalized active (or, where unreviewed, only active) text.
type ConsistencyReport struct {
	InterviewID string       `json:"interview_id"`
	GeneratedAt time.Time    `json:"generated_at"`
	Consistent  []ChainGroup `json:"consistent"`
	Conflicts   []ChainGroup `json:"conflicts"`
}

type chainKey struct {
	topic, person string
	time          time.Time
}

// BuildConsistency groups active fragments by their evidence chain and flags
// chains whose normalized claims disagree. Pending unreviewed text is excluded
// because it has not replaced the old evidence yet.
func BuildConsistency(interviewID string, fragments []domain.Fragment, now time.Time) ConsistencyReport {
	groups := map[chainKey][]domain.Fragment{}
	for _, f := range fragments {
		if f.Machine == nil {
			continue // unreviewed new fragment: not yet evidence
		}
		k := chainKey{f.Anchor.Topic, f.Anchor.Person, f.Anchor.Time}
		groups[k] = append(groups[k], f)
	}

	rep := ConsistencyReport{InterviewID: interviewID, GeneratedAt: now}
	for k, fs := range groups {
		group := ChainGroup{
			Topic: k.topic, Person: k.person,
			Time: k.time.Format(time.RFC3339), Consistent: true,
		}
		seen := map[string]struct{}{}
		for _, f := range fs {
			group.FragmentIDs = append(group.FragmentIDs, f.ID)
			claim := normalize(f.Machine.Text)
			group.Claims = append(group.Claims, claim)
			seen[claim] = struct{}{}
		}
		sort.Strings(group.FragmentIDs)
		if len(seen) > 1 {
			group.Consistent = false
			rep.Conflicts = append(rep.Conflicts, group)
		} else {
			rep.Consistent = append(rep.Consistent, group)
		}
	}
	sortGroups := func(xs []ChainGroup) {
		sort.Slice(xs, func(i, j int) bool {
			if xs[i].Time != xs[j].Time {
				return xs[i].Time < xs[j].Time
			}
			return xs[i].FragmentIDs[0] < xs[j].FragmentIDs[0]
		})
	}
	sortGroups(rep.Consistent)
	sortGroups(rep.Conflicts)
	return rep
}

// LoadAndReport is a convenience combining repository reads with both views.
func LoadAndReport(ctx context.Context, repo pipeline.Repository, interviewID string, now time.Time) (Summary, ConsistencyReport, error) {
	fragments, err := repo.ListFragments(ctx, interviewID)
	if err != nil {
		return Summary{}, ConsistencyReport{}, err
	}
	return BuildSummary(interviewID, fragments, now), BuildConsistency(interviewID, fragments, now), nil
}
