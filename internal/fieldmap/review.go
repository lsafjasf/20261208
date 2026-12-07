package fieldmap

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrConfirmationGate indicates that a human review did not satisfy the
// meaning/unit/grain confirmation gate. The failed attempt is still persisted.
var ErrConfirmationGate = errors.New("confirmation gate rejected correspondence")

// ConfirmCandidate records an explicit human confirmation for a candidate.
//
// Confirmation succeeds only when the reviewer's meaning, unit, and grain
// exactly match both qualified fields. A same-physical-name collision across
// tables can never be merged by name alone; its qualified identities remain
// separate.
func (l *Ledger) ConfirmCandidate(candidateID string, review Review, now time.Time) (*Mapping, error) {
	candidate, ok := l.CandidateByID(candidateID)
	if !ok {
		return nil, fmt.Errorf("candidate %q not found", candidateID)
	}
	matcher := l.Matcher()
	source, sourceOK := matcher.Field(candidate.Source)
	target, targetOK := matcher.Field(candidate.Target)

	timestamp := now.UTC().Format(time.RFC3339)
	if review.DecidedAt == "" {
		review.DecidedAt = timestamp
	}
	review.Meaning = strings.TrimSpace(review.Meaning)
	review.Unit = strings.TrimSpace(review.Unit)
	review.Grain = strings.TrimSpace(review.Grain)

	var validationErrors []string
	if review.Reviewer == "" {
		validationErrors = append(validationErrors, "reviewer is required")
	}
	if !sourceOK {
		validationErrors = append(validationErrors, "source field missing from catalog: "+candidate.Source.Display())
	}
	if !targetOK {
		validationErrors = append(validationErrors, "target field missing from catalog: "+candidate.Target.Display())
	}
	if sourceOK && targetOK && !candidate.DimensionMatch {
		validationErrors = append(validationErrors, candidate.DimensionDifferences...)
	}
	reviewed := Dimensions{Meaning: review.Meaning, Unit: review.Unit, Grain: review.Grain}
	if sourceOK {
		validationErrors = append(validationErrors, reviewed.Differences(source.Dimensions)...)
	}
	if targetOK {
		validationErrors = append(validationErrors, reviewed.Differences(target.Dimensions)...)
	}
	if candidate.CrossTable && candidate.SamePhysicalName {
		validationErrors = append(validationErrors,
			"same-named fields in different tables remain separate qualified identities")
	}
	validationErrors = uniqueStrings(validationErrors)

	mapping := l.upsertMapping(candidate, source, target, timestamp)
	attempt := Attempt{
		Action:  "confirm",
		At:      timestamp,
		Success: len(validationErrors) == 0,
		Errors:  validationErrors,
		Review:  &review,
	}
	mapping.Attempts = append(mapping.Attempts, attempt)
	mapping.UpdatedAt = timestamp

	if len(validationErrors) > 0 {
		mapping.Status = MappingPending
		l.setCandidateStatus(candidate.ID, CandidatePending)
		l.UpdatedAt = timestamp
		return mapping, fmt.Errorf("%w: %s", ErrConfirmationGate, strings.Join(validationErrors, "; "))
	}

	mapping.Status = MappingConfirmed
	mapping.Review = &review
	mapping.DimensionDifferences = nil
	l.setCandidateStatus(candidate.ID, CandidateConfirmed)
	l.UpdatedAt = timestamp
	return mapping, nil
}

// DecideSeparate records an explicit human decision to keep a candidate apart.
func (l *Ledger) DecideSeparate(candidateID, reviewer, action, note string, status MappingStatus, now time.Time) (*Mapping, error) {
	candidate, ok := l.CandidateByID(candidateID)
	if !ok {
		return nil, fmt.Errorf("candidate %q not found", candidateID)
	}
	if reviewer == "" {
		return nil, errors.New("reviewer is required for a separation decision")
	}
	if status != MappingRejected && status != MappingSeparated {
		return nil, fmt.Errorf("unsupported separation status %q", status)
	}
	timestamp := now.UTC().Format(time.RFC3339)
	matcher := l.Matcher()
	source, _ := matcher.Field(candidate.Source)
	target, _ := matcher.Field(candidate.Target)
	mapping := l.upsertMapping(candidate, source, target, timestamp)
	mapping.Status = status
	mapping.Review = &Review{
		Reviewer:  reviewer,
		Note:      note,
		DecidedAt: timestamp,
	}
	mapping.Attempts = append(mapping.Attempts, Attempt{
		Action:  action,
		At:      timestamp,
		Success: true,
		Review:  mapping.Review,
	})
	l.setCandidateStatus(candidate.ID, CandidateStatus(status))
	l.UpdatedAt = timestamp
	return mapping, nil
}

func (l *Ledger) upsertMapping(candidate Candidate, source, target Field, timestamp string) *Mapping {
	mappingID := StableID("map", candidate.Source.Key(), candidate.Target.Key())
	for i := range l.Mappings {
		if l.Mappings[i].ID == mappingID {
			l.Mappings[i].CandidateID = candidate.ID
			l.Mappings[i].Kind = candidate.Kind
			l.Mappings[i].Signals = append([]string(nil), candidate.Signals...)
			l.Mappings[i].DimensionDifferences = append([]string(nil), candidate.DimensionDifferences...)
			if source.Ref.valid() {
				l.Mappings[i].SourceDimensions = source.Dimensions
			}
			if target.Ref.valid() {
				l.Mappings[i].TargetDimensions = target.Dimensions
			}
			return &l.Mappings[i]
		}
	}
	mapping := Mapping{
		ID:                   mappingID,
		CandidateID:          candidate.ID,
		Kind:                 candidate.Kind,
		Source:               candidate.Source,
		Target:               candidate.Target,
		Signals:              append([]string(nil), candidate.Signals...),
		Status:               MappingPending,
		SourceDimensions:     source.Dimensions,
		TargetDimensions:     target.Dimensions,
		DimensionDifferences: append([]string(nil), candidate.DimensionDifferences...),
		Attempts:             []Attempt{},
		CreatedAt:            timestamp,
		UpdatedAt:            timestamp,
	}
	l.Mappings = append(l.Mappings, mapping)
	return &l.Mappings[len(l.Mappings)-1]
}

func (l *Ledger) setCandidateStatus(candidateID string, status CandidateStatus) {
	for i := range l.Candidates {
		if l.Candidates[i].ID == candidateID {
			l.Candidates[i].Status = status
			return
		}
	}
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
