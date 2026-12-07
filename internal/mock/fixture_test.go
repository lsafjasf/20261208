package mock_test

import (
	"testing"

	"decisionledger/internal/mock"
)

func TestFixtureContainsSimilarWordingAndDownstreamGraph(t *testing.T) {
	seed := mock.Fixture()
	_, second, _ := mock.SecondMeeting()
	if second.TopicID != mock.TopicID || second.PreviousVersionID != mock.TopicV1ID {
		t.Fatalf("跨会议版本必须通过稳定议题 ID 连接: %#v", second)
	}
	if len(seed.Tasks) < 4 {
		t.Fatal("mock 应包含直接任务与下游依赖")
	}
	if len(seed.Topics) != 1 || len(seed.Topics[0].Versions[0].Discussions) != 4 {
		t.Fatal("mock 首轮讨论不完整")
	}
}
