// Package mock 提供完全本地、确定性的演示夹具。
package mock

import (
	"time"

	"decisionledger/internal/domain"
)

const (
	TopicID     = "TOPIC-STDLIB-API"
	MeetingOne  = "MTG-20261118-ARCH"
	MeetingTwo  = "MTG-20261208-ARCH"
	TopicV1ID   = "TPV-STDLIB-API-V1"
	TopicV2ID   = "TPV-STDLIB-API-V2"
	ProposalID  = "PROP-STDLIB-LOCK"
	DisputeID   = "DSP-STDLIB-SCOPE"
	Discussion1 = "DISC-001"
	Discussion2 = "DISC-002"
	Discussion3 = "DISC-003"
	Discussion4 = "DISC-004"
	Discussion5 = "DISC-005"
)

// Seed 是 mock 送入服务的全部初始记录。
type Seed struct {
	Topics    []domain.Topic
	Meetings  []domain.MeetingVersion
	Disputes  []domain.Dispute
	Proposals []domain.Proposal
	Tasks     []domain.Task
}

// Fixture 返回固定内容，不读取网络或外部文件。
func Fixture() Seed {
	m1 := time.Date(2026, 11, 18, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))

	v1 := domain.TopicVersion{
		ID:        TopicV1ID,
		TopicID:   TopicID,
		Version:   1,
		MeetingID: MeetingOne,
		Status:    domain.TopicDiscussing,
		CreatedAt: m1,
		Dissents:  []domain.Dissent{},
		Discussions: []domain.Discussion{
			discussion(Discussion1, MeetingOne, "林舟", "建议将接口版本锁定在 Go 1.24 标准库，不引入第三方依赖。", domain.StanceProposal, m1.Add(5*time.Minute)),
			discussion(Discussion2, MeetingOne, "周宁", "我支持锁定 Go 1.24 标准库，外部依赖越少越稳。", domain.StanceSupport, m1.Add(12*time.Minute)),
			discussion(Discussion3, MeetingOne, "许岚", "我反对锁死范围。后续若标准库能力不足，团队会被迫绕路。", domain.StanceOppose, m1.Add(20*time.Minute)),
			discussion(Discussion4, MeetingOne, "顾言", "可以锁定结论，但需要留下参与人证据，便于以后审计。", domain.StanceSupport, m1.Add(28*time.Minute)),
		},
	}
	for index := range v1.Discussions {
		v1.Discussions[index].TopicID = TopicID
		v1.Discussions[index].TopicVersionID = TopicV1ID
	}

	return Seed{
		Topics: []domain.Topic{{
			ID:       TopicID,
			Title:    "接口依赖与版本策略",
			Versions: []domain.TopicVersion{v1},
		}},
		Meetings: []domain.MeetingVersion{{
			ID:              "MTV-20261118-ARCH-V1",
			MeetingID:       MeetingOne,
			Version:         1,
			Title:           "架构评审",
			HeldAt:          m1,
			TopicIDs:        []string{TopicID},
			TopicVersionIDs: []string{TopicV1ID},
			Change:          "首次讨论稳定议题 TOPIC-STDLIB-API",
			CreatedAt:       m1,
		}},
		Disputes: []domain.Dispute{{
			ID:                      DisputeID,
			TopicID:                 TopicID,
			TopicVersionID:          TopicV1ID,
			MeetingID:               MeetingOne,
			Question:                "锁定 Go 标准库是否会让未来实现失去弹性？",
			SupportDiscussionIDs:    []string{Discussion1, Discussion2, Discussion4},
			OppositionDiscussionIDs: []string{Discussion3},
			Status:                  domain.DisputeOpen,
			OpenedAt:                m1.Add(20 * time.Minute),
		}},
		Proposals: []domain.Proposal{{
			ID:             ProposalID,
			TopicID:        TopicID,
			TopicVersionID: TopicV1ID,
			MeetingID:      MeetingOne,
			Participant:    "林舟",
			Text:           "按标准库锁定方案推进接口与发布任务。",
			Status:         domain.ProposalOpen,
		}},
		Tasks: []domain.Task{
			{ID: "TASK-API-01", ProposalID: ProposalID, Title: "冻结接口版本清单", Owner: "周宁", Status: domain.TaskInProgress},
			{ID: "TASK-API-02", ProposalID: ProposalID, Title: "完成依赖白名单", Owner: "顾言", Status: domain.TaskCompleted},
			{ID: "TASK-DOC-01", ProposalID: "PROP-DOCUMENTATION", Title: "更新接入文档", Owner: "林舟", Status: domain.TaskPlanned, DependsOnTaskIDs: []string{"TASK-API-01"}},
			{ID: "TASK-REL-01", ProposalID: "PROP-RELEASE", Title: "生成发布检查单", Owner: "许岚", Status: domain.TaskInProgress, DependsOnTaskIDs: []string{"TASK-DOC-01"}},
			{ID: "TASK-OBS-01", ProposalID: "PROP-OBSERVABILITY", Title: "补充运行监控", Owner: "顾言", Status: domain.TaskPlanned},
		},
	}
}

func discussion(id, meetingID, participant, text, stance string, at time.Time) domain.Discussion {
	return domain.Discussion{
		ID: id, MeetingID: meetingID, Participant: participant,
		Text: text, Stance: stance, CreatedAt: at,
	}
}

// SecondMeeting 返回跨会议延续的第二轮讨论；稳定 TopicID 不变。
func SecondMeeting() (domain.MeetingVersion, domain.TopicVersion, []domain.Discussion) {
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	d := discussion(Discussion5, MeetingTwo, "沈清", "接口版本继续锁定在 Go 1.24 标准库，不引入外部依赖。", domain.StanceNeutral, at.Add(8*time.Minute))
	d.TopicVersionID = TopicV2ID
	v2 := domain.TopicVersion{
		ID: TopicV2ID, TopicID: TopicID, Version: 2, MeetingID: MeetingTwo,
		PreviousVersionID: TopicV1ID, Status: domain.TopicDiscussing,
		Discussions: []domain.Discussion{d}, Dissents: []domain.Dissent{}, CreatedAt: at,
	}
	meeting := domain.MeetingVersion{
		ID: "MTV-20261208-ARCH-V1", MeetingID: MeetingTwo, Version: 1,
		Title: "架构评审（续）", HeldAt: at,
		TopicIDs: []string{TopicID}, TopicVersionIDs: []string{TopicV2ID},
		Change:    "延续稳定议题 TOPIC-STDLIB-API，新增近似措辞发言",
		CreatedAt: at,
	}
	return meeting, v2, []domain.Discussion{d}
}
