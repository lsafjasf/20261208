package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"decisionledger/internal/domain"
	"decisionledger/internal/mock"
	"decisionledger/internal/store"
)

func TestRecordsRemainInSeparateJSONFiles(t *testing.T) {
	seed := mock.Fixture()
	state := &store.State{
		Topics:    seed.Topics,
		Meetings:  seed.Meetings,
		Disputes:  seed.Disputes,
		Proposals: seed.Proposals,
		Tasks:     seed.Tasks,
		ActionChanges: []domain.ActionChange{{
			ID: "CHG-1", ProposalID: mock.ProposalID, TaskID: "TASK-API-01",
			Kind: domain.ActionDownstreamCheck, FromStatus: domain.TaskPlanned,
			ToStatus: domain.TaskBlocked, Reason: "test", Downstream: true,
		}},
	}
	dir := t.TempDir()
	st := store.New(dir)
	if err := st.Save(state); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	expected := []string{
		store.TopicsName, store.MeetingsName, store.DisputesName,
		store.ProposalsName, store.TasksName, store.ActionChangesName,
	}
	for _, name := range expected {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("独立文件 %s 缺失: %v", name, err)
		}
		if len(raw) == 0 {
			t.Fatalf("独立文件 %s 为空", name)
		}
	}

	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("重载失败: %v", err)
	}
	if len(loaded.Topics) != 1 || len(loaded.Meetings) != 1 ||
		len(loaded.Disputes) != 1 || len(loaded.Proposals) != 1 ||
		len(loaded.Tasks) != len(state.Tasks) || len(loaded.ActionChanges) != 1 {
		t.Fatalf("分文件重载记录不完整: %#v", loaded)
	}
}
