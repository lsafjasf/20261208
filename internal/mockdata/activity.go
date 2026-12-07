package mockdata

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"sort"
	"time"

	"contribution/internal/domain"
)

type ActivityPlan struct {
	MemberID string `json:"member_id"`
	TaskID   string `json:"task_id"`
	Commits  int    `json:"commits"`
	Comments int    `json:"comments"`
	Meetings int    `json:"meetings"`
}

// GenerateActivities creates anonymized activity records locally. No source
// system or network is involved; the same seed and plans are reproducible.
func GenerateActivities(seed int64, start time.Time, plans []ActivityPlan) []domain.Activity {
	rng := rand.New(rand.NewPCG(uint64(uint32(seed)), uint64(uint32(seed>>32))+1))
	activities := make([]domain.Activity, 0)
	sequence := 0

	for _, plan := range plans {
		add := func(kind domain.ActivityKind, count int) {
			for index := 0; index < count; index++ {
				sequence++
				minutes := rng.IntN(72 * 60)
				activity := domain.Activity{
					ID:          fmt.Sprintf("mock-activity-%04d", sequence),
					MemberID:    plan.MemberID,
					TaskID:      plan.TaskID,
					Kind:        kind,
					OccurredAt:  start.Add(time.Duration(minutes) * time.Minute).UTC(),
					Summary:     summaryFor(kind),
					Source:      "local-mock",
					Anonymous:   true,
					AnonymousAs: alias(plan.MemberID, seed),
				}
				activities = append(activities, activity)
			}
		}
		add(domain.ActivityCommit, plan.Commits)
		add(domain.ActivityComment, plan.Comments)
		add(domain.ActivityMeeting, plan.Meetings)
	}
	sort.Slice(activities, func(i, j int) bool {
		if activities[i].OccurredAt.Equal(activities[j].OccurredAt) {
			return activities[i].ID < activities[j].ID
		}
		return activities[i].OccurredAt.Before(activities[j].OccurredAt)
	})
	return activities
}

func alias(memberID string, seed int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", memberID, seed)))
	return fmt.Sprintf("anon-%x", sum[:4])
}

func summaryFor(kind domain.ActivityKind) string {
	switch kind {
	case domain.ActivityCommit:
		return "anonymous commit record"
	case domain.ActivityComment:
		return "anonymous review comment record"
	case domain.ActivityMeeting:
		return "anonymous meeting attendance record"
	default:
		return "anonymous activity record"
	}
}
