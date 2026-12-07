package ledger_test

import (
	"errors"
	"testing"
	"time"

	"decisionledger/internal/domain"
	"decisionledger/internal/ledger"
	"decisionledger/internal/mock"
	"decisionledger/internal/store"
)

func fixedClock() time.Time {
	return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
}

func newFixtureLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	seed := mock.Fixture()
	state := &store.State{
		Topics:    seed.Topics,
		Meetings:  seed.Meetings,
		Disputes:  seed.Disputes,
		Proposals: seed.Proposals,
		Tasks:     seed.Tasks,
	}
	l := ledger.New(store.New(t.TempDir()), state)
	l.SetClock(fixedClock)
	return l
}

func findVersion(t *testing.T, l *ledger.Ledger, topicID, versionID string) *domain.TopicVersion {
	t.Helper()
	for index := range l.State().Topics {
		topic := &l.State().Topics[index]
		if topic.ID != topicID {
			continue
		}
		for versionIndex := range topic.Versions {
			if topic.Versions[versionIndex].ID == versionID {
				return &topic.Versions[versionIndex]
			}
		}
	}
	t.Fatalf("缺少议题版本 %s/%s", topicID, versionID)
	return nil
}

func lockFixtureConclusion(t *testing.T, l *ledger.Ledger) *domain.Conclusion {
	t.Helper()
	conclusion, err := l.LockConclusion(
		mock.TopicID,
		mock.TopicV1ID,
		"接口版本应保持在 Go 1.24 标准库，不要增加第三方依赖。",
		"林舟",
		[]string{mock.Discussion1, mock.Discussion2, mock.Discussion4},
	)
	if err != nil {
		t.Fatalf("锁定结论失败: %v", err)
	}
	return conclusion
}

func TestLockedConclusionSurvivesSimilarWordingInNextMeeting(t *testing.T) {
	l := newFixtureLedger(t)
	locked := lockFixtureConclusion(t, l)
	oldText := locked.Text
	oldLockedAt := locked.LockedAt
	oldEvidence := append([]domain.ParticipantEvidence(nil), locked.Evidence...)

	if len(locked.Evidence) != 3 {
		t.Fatalf("应固化三条参与人证据，得到 %d", len(locked.Evidence))
	}
	if locked.Evidence[0].Participant == "" || locked.Evidence[0].Excerpt == "" {
		t.Fatal("参与人证据必须包含人员和原文摘录")
	}

	meeting, v2, _ := mock.SecondMeeting()
	if _, err := l.AddMeeting(meeting, v2); err != nil {
		t.Fatalf("追加第二次会议失败: %v", err)
	}
	v1 := findVersion(t, l, mock.TopicID, mock.TopicV1ID)
	if v1.Conclusion.Text != oldText || !v1.Conclusion.LockedAt.Equal(oldLockedAt) {
		t.Fatal("新一轮相似措辞不得改写已锁定结论")
	}
	if len(v1.Conclusion.Evidence) != len(oldEvidence) {
		t.Fatal("已锁定参与人证据不得被新一轮发言替换")
	}
	if len(v1.Dissents) != 1 || v1.Dissents[0].DiscussionID != mock.Discussion3 {
		t.Fatal("结论锁定后反对意见不能消失")
	}

	v2After := findVersion(t, l, mock.TopicID, mock.TopicV2ID)
	if v2After.PreviousVersionID != mock.TopicV1ID || v2After.TopicID != mock.TopicID {
		t.Fatal("跨会议版本必须由稳定议题标识与上一版本连接")
	}
	if v2After.Conclusion != nil {
		t.Fatal("新会议发言不能自动生成或改写结论")
	}
	if len(v2After.Discussions[0].Similar) == 0 {
		t.Fatal("mock 中相近措辞应被本地检测并标注")
	}
	foundConclusion := false
	for _, match := range v2After.Discussions[0].Similar {
		if match.Kind == "conclusion" && match.TargetID == "CONCL-"+mock.TopicV1ID {
			foundConclusion = true
		}
	}
	if !foundConclusion {
		t.Fatalf("相似标注应指回锁定结论，得到 %#v", v2After.Discussions[0].Similar)
	}

	lockedAgain, err := l.LockConclusion(
		mock.TopicID, mock.TopicV1ID, "second", "second-locker",
		[]string{mock.Discussion1},
	)
	if !errors.Is(err, ledger.ErrInvalidTransition) || lockedAgain != nil {
		t.Fatal("已锁定结论不能被隐式重复锁定")
	}
}

func TestReopenRequiresBasisAndKeepsHistoryAndDissent(t *testing.T) {
	l := newFixtureLedger(t)
	locked := lockFixtureConclusion(t, l)

	if _, err := l.ReopenConclusion(mock.TopicID, mock.TopicV1ID, "许岚", "", "", nil); !errors.Is(err, ledger.ErrMissingBasis) {
		t.Fatalf("无依据重开必须被拒绝，得到 %v", err)
	}
	if _, err := l.ReopenConclusion(mock.TopicID, mock.TopicV1ID, "许岚",
		"标准库能力评估出现缺口", "复核记录", []string{"DISC-UNKNOWN"}); err == nil {
		t.Fatal("重开证据必须属于同一稳定议题")
	}

	meeting, v2, _ := mock.SecondMeeting()
	if _, err := l.AddMeeting(meeting, v2); err != nil {
		t.Fatalf("追加续会失败: %v", err)
	}
	record, err := l.ReopenConclusion(
		mock.TopicID,
		mock.TopicV1ID,
		"许岚",
		"续会发现标准库范围不足以覆盖导出场景",
		"2026-12-08 续会讨论 DISC-005 与风险复核记录",
		[]string{mock.Discussion5},
	)
	if err != nil {
		t.Fatalf("带依据重开失败: %v", err)
	}
	if record.Reason == "" || record.Basis == "" {
		t.Fatal("重开记录必须保留理由与依据")
	}
	v1 := findVersion(t, l, mock.TopicID, mock.TopicV1ID)
	if v1.Status != domain.TopicReopened || v1.Conclusion.State != domain.TopicReopened {
		t.Fatal("重开后议题版本应进入 reopened")
	}
	if v1.Conclusion.Text != locked.Text || len(v1.Conclusion.Evidence) != len(locked.Evidence) {
		t.Fatal("重开不能删除旧结论文本与参与人证据")
	}
	if len(v1.Dissents) != 1 {
		t.Fatal("重开也不能删除反对意见")
	}
	if len(v1.Conclusion.History) != 1 || v1.Conclusion.History[0].Text != locked.Text {
		t.Fatal("重开前结论必须保留在历史快照中")
	}
	if len(v1.Conclusion.Reopenings) != 1 {
		t.Fatal("重开记录应单独留存")
	}
}
