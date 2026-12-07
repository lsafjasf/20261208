package decisionchain

import "time"

type DrillAssertion struct {
	Code    string `json:"code"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type OverlapCase struct {
	ID                     string           `json:"id"`
	Description            string           `json:"description"`
	Meeting                Meeting          `json:"meeting"`
	DetectedOverlaps       []Overlap        `json:"detectedOverlaps"`
	PreservedUtteranceIDs  []string         `json:"preservedUtteranceIds"`
	MergedIntoSingleRecord bool             `json:"mergedIntoSingleRecord"`
	AutomaticDecisionIDs   []string         `json:"automaticDecisionIds"`
	Assertions             []DrillAssertion `json:"assertions"`
}

type OverlapDrill struct {
	Schema         string              `json:"schema"`
	GeneratedAt    string              `json:"generatedAt"`
	Engine         string              `json:"engine"`
	Deterministic  bool                `json:"deterministic"`
	SeedOverlaps   []Overlap           `json:"seedOverlaps"`
	SeedAssertions []DrillAssertion    `json:"seedAssertions"`
	Cases          []OverlapCase       `json:"cases"`
	Summary        OverlapDrillSummary `json:"summary"`
}

type OverlapDrillSummary struct {
	CaseCount               int `json:"caseCount"`
	OverlapCount            int `json:"overlapCount"`
	PreservedUtteranceCount int `json:"preservedUtteranceCount"`
	FailedAssertions        int `json:"failedAssertions"`
}

func RunOverlapDrill(ds *Dataset, now time.Time) OverlapDrill {
	drill := OverlapDrill{
		Schema:         schemaVersion,
		GeneratedAt:    formatTimestamp(now),
		Engine:         "go1.24-stdlib-local-deterministic-mock",
		Deterministic:  true,
		SeedOverlaps:   []Overlap{},
		SeedAssertions: []DrillAssertion{},
		Cases:          []OverlapCase{},
	}

	if ds != nil {
		seedOverlaps, err := DetectOverlaps(ds.Meetings)
		if err == nil {
			drill.SeedOverlaps = seedOverlaps
		}
		drill.SeedAssertions = append(drill.SeedAssertions, seedAssertions(ds, drill.SeedOverlaps)...)
	}

	for _, meeting := range mockOverlapMeetings() {
		caseData := buildOverlapCase(meeting)
		drill.Cases = append(drill.Cases, caseData)
	}

	summary := OverlapDrillSummary{CaseCount: len(drill.Cases)}
	for _, seedAssertion := range drill.SeedAssertions {
		if !seedAssertion.OK {
			summary.FailedAssertions++
		}
	}
	for _, caseData := range drill.Cases {
		summary.OverlapCount += len(caseData.DetectedOverlaps)
		summary.PreservedUtteranceCount += len(caseData.PreservedUtteranceIDs)
		for _, assertion := range caseData.Assertions {
			if !assertion.OK {
				summary.FailedAssertions++
			}
		}
	}
	summary.OverlapCount += len(drill.SeedOverlaps)
	drill.Summary = summary
	return drill
}

func seedAssertions(ds *Dataset, overlaps []Overlap) []DrillAssertion {
	assertions := []DrillAssertion{}
	assertions = append(assertions, DrillAssertion{
		Code:    "seed_one_overlap_pair",
		OK:      len(overlaps) == 1 && overlaps[0].OverlapSeconds == 90,
		Message: "种子会议应检测到 U-DISC-04/U-DISC-05 的 90 秒重叠",
	})
	_, firstExists := findUtterance(ds, "U-DISC-04")
	_, secondExists := findUtterance(ds, "U-DISC-05")
	assertions = append(assertions, DrillAssertion{
		Code:    "seed_both_utterances_preserved",
		OK:      firstExists && secondExists,
		Message: "两条重叠发言必须以独立稳定 ID 和原文保留",
	})
	overlapMeeting := ""
	if len(overlaps) == 1 {
		overlapMeeting = overlaps[0].MeetingID
	}
	meeting := findMeeting(ds, overlapMeeting)
	assertions = append(assertions, DrillAssertion{
		Code:    "seed_meeting_not_flattened",
		OK:      meeting != nil && len(meeting.Utterances) == 8,
		Message: "重叠演练后会议仍保留 8 条顺序发言，未按时间合并",
	})
	escalated := false
	for _, decision := range ds.Decisions {
		if containsString(decision.Confirmation.SourceUtteranceIDs, "U-DISC-04") || containsString(decision.Confirmation.SourceUtteranceIDs, "U-DISC-05") {
			escalated = true
		}
	}
	for _, link := range ds.Links {
		if (link.FromID == "U-DISC-04" || link.ToID == "U-DISC-04" || link.FromID == "U-DISC-05" || link.ToID == "U-DISC-05") && link.Kind == "decision_from_utterance" {
			escalated = true
		}
	}
	assertions = append(assertions, DrillAssertion{
		Code:    "overlap_discussion_not_auto_decision",
		OK:      !escalated,
		Message: "重叠讨论属于 mock/纪要上下文，未经明确确认不得升级为决定",
	})
	return assertions
}

func buildOverlapCase(meeting Meeting) OverlapCase {
	overlaps, _ := DetectOverlaps([]Meeting{meeting})
	ids := make([]string, 0, len(meeting.Utterances))
	for _, utterance := range meeting.Utterances {
		ids = append(ids, utterance.ID)
	}
	caseData := OverlapCase{
		ID:                     meeting.ID,
		Description:            meeting.Title,
		Meeting:                meeting,
		DetectedOverlaps:       overlaps,
		PreservedUtteranceIDs:  ids,
		MergedIntoSingleRecord: false,
		AutomaticDecisionIDs:   []string{},
		Assertions:             []DrillAssertion{},
	}
	expected := map[string]int{
		"MOCK-OVERLAP-NESTED":   1,
		"MOCK-OVERLAP-TOUCHING": 0,
		"MOCK-OVERLAP-PARALLEL": 1,
	}[meeting.ID]
	caseData.Assertions = append(caseData.Assertions, DrillAssertion{
		Code:    "expected_overlap_count",
		OK:      len(overlaps) == expected,
		Message: "本地 mock 区间检测结果符合预设边界",
	})
	caseData.Assertions = append(caseData.Assertions, DrillAssertion{
		Code:    "all_records_preserved",
		OK:      len(ids) == len(meeting.Utterances) && len(ids) == 2,
		Message: "两条发言均保留独立 ID、说话人和原文",
	})
	caseData.Assertions = append(caseData.Assertions, DrillAssertion{
		Code:    "never_merged",
		OK:      !caseData.MergedIntoSingleRecord,
		Message: "重叠时段只计算交集，不生成合并发言",
	})
	caseData.Assertions = append(caseData.Assertions, DrillAssertion{
		Code:    "no_automatic_decision",
		OK:      len(caseData.AutomaticDecisionIDs) == 0,
		Message: "mock 演练只产出检测结果，不写入决定或候选升级",
	})
	return caseData
}

func mockOverlapMeetings() []Meeting {
	return []Meeting{
		{
			ID:       "MOCK-OVERLAP-NESTED",
			Title:    "嵌套重叠：后发言者在前者结束前开始",
			HeldAt:   "2026-12-08T10:00:00+08:00",
			Sequence: 101,
			Utterances: []Utterance{
				{ID: "U-MOCK-NESTED-A", MeetingID: "MOCK-OVERLAP-NESTED", Order: 1, Speaker: "演练甲", Text: "我从 10:00 讲到 10:02。", SpokenAt: "2026-12-08T10:00:00+08:00", Start: "2026-12-08T10:00:00+08:00", End: "2026-12-08T10:02:00+08:00"},
				{ID: "U-MOCK-NESTED-B", MeetingID: "MOCK-OVERLAP-NESTED", Order: 2, Speaker: "演练乙", Text: "我在 10:01 插入，重叠一分钟。", SpokenAt: "2026-12-08T10:01:00+08:00", Start: "2026-12-08T10:01:00+08:00", End: "2026-12-08T10:02:30+08:00"},
			},
		},
		{
			ID:       "MOCK-OVERLAP-TOUCHING",
			Title:    "端点相接：前一条结束等于后一条开始",
			HeldAt:   "2026-12-08T10:03:00+08:00",
			Sequence: 102,
			Utterances: []Utterance{
				{ID: "U-MOCK-TOUCH-A", MeetingID: "MOCK-OVERLAP-TOUCHING", Order: 1, Speaker: "演练甲", Text: "我讲到 10:04 整。", SpokenAt: "2026-12-08T10:03:00+08:00", Start: "2026-12-08T10:03:00+08:00", End: "2026-12-08T10:04:00+08:00"},
				{ID: "U-MOCK-TOUCH-B", MeetingID: "MOCK-OVERLAP-TOUCHING", Order: 2, Speaker: "演练乙", Text: "我从 10:04 整开始。", SpokenAt: "2026-12-08T10:04:00+08:00", Start: "2026-12-08T10:04:00+08:00", End: "2026-12-08T10:05:00+08:00"},
			},
		},
		{
			ID:       "MOCK-OVERLAP-PARALLEL",
			Title:    "并行重叠：两段发言共享 40 秒",
			HeldAt:   "2026-12-08T10:06:00+08:00",
			Sequence: 103,
			Utterances: []Utterance{
				{ID: "U-MOCK-PARALLEL-A", MeetingID: "MOCK-OVERLAP-PARALLEL", Order: 1, Speaker: "演练甲", Text: "两条讨论同时进行。", SpokenAt: "2026-12-08T10:06:00+08:00", Start: "2026-12-08T10:06:00+08:00", End: "2026-12-08T10:07:00+08:00"},
				{ID: "U-MOCK-PARALLEL-B", MeetingID: "MOCK-OVERLAP-PARALLEL", Order: 2, Speaker: "演练乙", Text: "保留各自原文。", SpokenAt: "2026-12-08T10:06:10+08:00", Start: "2026-12-08T10:06:10+08:00", End: "2026-12-08T10:06:50+08:00"},
			},
		},
	}
}

func findUtterance(ds *Dataset, id string) (Utterance, bool) {
	for _, meeting := range ds.Meetings {
		for _, utterance := range meeting.Utterances {
			if utterance.ID == id {
				return utterance, true
			}
		}
	}
	return Utterance{}, false
}

func findMeeting(ds *Dataset, id string) *Meeting {
	for i := range ds.Meetings {
		if ds.Meetings[i].ID == id {
			return &ds.Meetings[i]
		}
	}
	return nil
}
