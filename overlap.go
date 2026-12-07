package decisionchain

import (
	"fmt"
	"sort"
	"time"
)

type Overlap struct {
	MeetingID      string `json:"meetingId"`
	FirstID        string `json:"firstId"`
	SecondID       string `json:"secondId"`
	SpeakerA       string `json:"speakerA"`
	SpeakerB       string `json:"speakerB"`
	OverlapStart   string `json:"overlapStart"`
	OverlapEnd     string `json:"overlapEnd"`
	OverlapSeconds int    `json:"overlapSeconds"`
}

type interval struct {
	start time.Time
	end   time.Time
}

func utteranceInterval(u *Utterance) (interval, error) {
	startText := u.Start
	if startText == "" {
		startText = u.SpokenAt
	}
	endText := u.End
	if endText == "" {
		endText = startText
	}
	start, err := parseTimestamp(startText)
	if err != nil {
		return interval{}, fmt.Errorf("utterance %s start: %w", u.ID, err)
	}
	end, err := parseTimestamp(endText)
	if err != nil {
		return interval{}, fmt.Errorf("utterance %s end: %w", u.ID, err)
	}
	if end.Before(start) {
		return interval{}, fmt.Errorf("utterance %s ends before it starts", u.ID)
	}
	return interval{start: start, end: end}, nil
}

// DetectOverlaps finds every pair of preserved utterance intervals. Overlapping
// utterances remain separate records; this function never merges speakers.
func DetectOverlaps(meetings []Meeting) ([]Overlap, error) {
	var overlaps []Overlap
	for _, meeting := range meetings {
		utterances := make([]*Utterance, 0, len(meeting.Utterances))
		for i := range meeting.Utterances {
			utterances = append(utterances, &meeting.Utterances[i])
		}
		sort.SliceStable(utterances, func(i, j int) bool {
			if utterances[i].Order != utterances[j].Order {
				return utterances[i].Order < utterances[j].Order
			}
			return utterances[i].ID < utterances[j].ID
		})
		intervals := make(map[string]interval, len(utterances))
		for _, utterance := range utterances {
			part, err := utteranceInterval(utterance)
			if err != nil {
				return nil, err
			}
			intervals[utterance.ID] = part
		}
		for i := 0; i < len(utterances); i++ {
			for j := i + 1; j < len(utterances); j++ {
				first := utterances[i]
				second := utterances[j]
				a := intervals[first.ID]
				b := intervals[second.ID]
				start := maxTime(a.start, b.start)
				end := minTime(a.end, b.end)
				if !start.Before(end) {
					continue
				}
				overlaps = append(overlaps, Overlap{
					MeetingID:      meeting.ID,
					FirstID:        first.ID,
					SecondID:       second.ID,
					SpeakerA:       first.Speaker,
					SpeakerB:       second.Speaker,
					OverlapStart:   formatTimestamp(start),
					OverlapEnd:     formatTimestamp(end),
					OverlapSeconds: int(end.Sub(start).Seconds()),
				})
			}
		}
	}
	sort.SliceStable(overlaps, func(i, j int) bool {
		if overlaps[i].MeetingID != overlaps[j].MeetingID {
			return overlaps[i].MeetingID < overlaps[j].MeetingID
		}
		return overlaps[i].FirstID < overlaps[j].FirstID
	})
	return overlaps, nil
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
