package ledger

import (
	"fmt"
	"sort"
	"time"

	"dstdayledger/internal/model"
)

// CalendarView binds a persisted calendar reference to the Go location used
// for grouping unified instants into business days.
type CalendarView struct {
	Ref      model.CalendarRef
	Location *time.Location
}

// BuildSummary derives one immutable summary version from coordinates and an
// append-only revision sequence. It never mutates the supplied coordinates or
// earlier summary versions.
func BuildSummary(
	version int,
	trigger string,
	createdAt time.Time,
	calendar CalendarView,
	coordinates []model.Coordinate,
	revisions []model.Revision,
	sourceCoordinateFile string,
	revisionSequenceFile string,
	basedOnVersionID string,
	notes []string,
) (*model.SummaryVersion, error) {
	if calendar.Location == nil {
		return nil, fmt.Errorf("ledger: calendar %q has no location", calendar.Ref.CalendarID)
	}

	type dayBuilder struct {
		total model.DayTotal
		hours map[string]*model.HourTotal
	}
	days := make(map[string]*dayBuilder)
	referenced := make([]string, 0, len(coordinates))

	ensureDay := func(dayKey string) *dayBuilder {
		day, ok := days[dayKey]
		if !ok {
			day = &dayBuilder{
				total: model.DayTotal{CalendarID: calendar.Ref.CalendarID, Timezone: calendar.Ref.Timezone},
				hours: map[string]*model.HourTotal{},
			}
			days[dayKey] = day
		}
		return day
	}

	for _, coordinate := range coordinates {
		if !coordinate.IncludedInSummary {
			if coordinate.BoundaryKind == model.BoundarySpringGap {
				day := ensureDay(coordinate.BusinessDate)
				day.total.BoundaryGapCount++
			}
			continue
		}

		unified, err := time.Parse(time.RFC3339, coordinate.UnifiedTime)
		if err != nil {
			return nil, fmt.Errorf("ledger: coordinate %s has invalid unified time: %w", coordinate.ID, err)
		}
		calendarTime := unified.In(calendar.Location)
		dayKey := calendarTime.Format(calendar.Ref.DayKeyLayout)
		day := ensureDay(dayKey)

		day.total.CoordinateCount++
		if coordinate.BoundaryKind == model.BoundaryFallRepeat {
			day.total.RepeatedOccurrenceCount++
		}
		if coordinate.RecordKind == "original_hour_coordinate" {
			day.total.OriginalValue += coordinate.Value
		} else {
			day.total.RevisionValue += coordinate.Value
		}
		referenced = append(referenced, coordinate.ID)

		hourKey := fmt.Sprintf("%02d#%d", calendarTime.Hour(), coordinate.Occurrence)
		hour := day.hours[hourKey]
		if hour == nil {
			hour = &model.HourTotal{LocalHour: fmt.Sprintf("%02d", calendarTime.Hour()), Occurrence: coordinate.Occurrence}
			day.hours[hourKey] = hour
		}
		hour.CoordinateIDs = append(hour.CoordinateIDs, coordinate.ID)
		hour.Count++
		hour.Value += coordinate.Value
	}

	coordinateByID := make(map[string]model.Coordinate, len(coordinates))
	for _, coordinate := range coordinates {
		coordinateByID[coordinate.ID] = coordinate
	}
	appliedRevisionIDs := make([]string, 0, len(revisions))
	for _, revision := range revisions {
		if revision.NewCoordinate != nil {
			appliedRevisionIDs = append(appliedRevisionIDs, revision.RevisionID)
		}
		if revision.Kind != "manual_adjustment" || revision.Delta == 0 {
			continue
		}
		target, ok := coordinateByID[revision.TargetCoordinateID]
		if !ok {
			return nil, fmt.Errorf("ledger: revision %s targets unknown coordinate %s",
				revision.RevisionID, revision.TargetCoordinateID)
		}
		unified, err := time.Parse(time.RFC3339, target.UnifiedTime)
		if err != nil {
			return nil, fmt.Errorf("ledger: target %s has invalid unified time: %w", target.ID, err)
		}
		dayKey := unified.In(calendar.Location).Format(calendar.Ref.DayKeyLayout)
		day := ensureDay(dayKey)
		day.total.RevisionValue += revision.Delta
		appliedRevisionIDs = append(appliedRevisionIDs, revision.RevisionID)
	}

	dayKeys := make([]string, 0, len(days))
	for dayKey := range days {
		dayKeys = append(dayKeys, dayKey)
	}
	sort.Strings(dayKeys)

	resultDays := make([]model.DayTotal, 0, len(dayKeys))
	for _, dayKey := range dayKeys {
		builder := days[dayKey]
		hours := make([]model.HourTotal, 0, len(builder.hours))
		for _, hour := range builder.hours {
			hours = append(hours, *hour)
		}
		sort.Slice(hours, func(i, j int) bool {
			if hours[i].LocalHour != hours[j].LocalHour {
				return hours[i].LocalHour < hours[j].LocalHour
			}
			return hours[i].Occurrence < hours[j].Occurrence
		})
		builder.total.BusinessDate = dayKey
		builder.total.Hours = hours
		builder.total.FinalValue = builder.total.OriginalValue + builder.total.RevisionValue
		resultDays = append(resultDays, builder.total)
	}

	return &model.SummaryVersion{
		SchemaVersion:           model.SchemaVersion,
		Version:                 version,
		VersionID:               fmt.Sprintf("summary-v%d", version),
		Trigger:                 trigger,
		CreatedAt:               createdAt.UTC().Format(time.RFC3339),
		Immutable:               true,
		Calendar:                calendar.Ref,
		BasedOnVersionID:        basedOnVersionID,
		SourceCoordinateFile:    sourceCoordinateFile,
		RevisionSequenceFile:    revisionSequenceFile,
		AppliedRevisionIDs:      appliedRevisionIDs,
		CoordinateIDsReferenced: referenced,
		Days:                    resultDays,
		Notes:                   append([]string(nil), notes...),
	}, nil
}
