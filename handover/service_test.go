package handover

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	svc, err := NewService(t.TempDir())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	fixed := time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return fixed })
	return svc
}

func confirmAllDutyItems(t *testing.T, svc *Service, h *Handoff) {
	t.Helper()
	for i := range h.Items {
		it := &h.Items[i]
		switch it.Category {
		case DutyMaterial, DutyErrata:
			if _, err := svc.ConfirmItem(h.ID, it.ID, it.AssigneeID); err != nil {
				t.Fatalf("确认 %s 失败: %v", it.ID, err)
			}
		case DutyApproval:
			if _, err := svc.ApproveItem(h.ID, it.ID, it.AssigneeID, "同意"); err != nil {
				t.Fatalf("审批 %s 失败: %v", it.ID, err)
			}
		}
	}
}

func TestApplyDerivedKeyIdempotent(t *testing.T) {
	svc := newTestService(t)
	req := MockMainRequest()
	req.Key = "" // 触发内容派生键

	first, err := svc.Apply(req)
	if err != nil {
		t.Fatalf("首次 Apply: %v", err)
	}
	if first.Replayed {
		t.Fatal("首次申请不应是回放")
	}
	second, err := svc.Apply(req)
	if err != nil {
		t.Fatalf("重复 Apply: %v", err)
	}
	if !second.Replayed || second.Handoff.ID != first.Handoff.ID {
		t.Fatalf("重复申请应幂等返回同一单: first=%s second=%s replayed=%v",
			first.Handoff.ID, second.Handoff.ID, second.Replayed)
	}
	list, err := svc.ListHandoffs()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("交接单数量 = %d，期望 1", len(list))
	}
	events, _ := svc.Events()
	applied := 0
	for _, ev := range events {
		if ev.Type == "handoff.applied" {
			applied++
		}
	}
	if applied != 1 {
		t.Fatalf("handoff.applied 事件数 = %d，期望 1", applied)
	}
}

func TestApplyRejectsInactiveRecipient(t *testing.T) {
	svc := newTestService(t)
	org, err := svc.Org()
	if err != nil {
		t.Fatal(err)
	}
	for i := range org.Users {
		if org.Users[i].ID == MockRecipientBob {
			org.Users[i].Active = false
		}
	}
	if err := svc.Store().SaveOrg(org); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Apply(MockMainRequest())
	if !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("停用接收人应被范围校验拒绝，实际 %v", err)
	}
}

func TestCompleteBlockedThenCompletedTransfersOwner(t *testing.T) {
	svc := newTestService(t)
	res, err := svc.Apply(MockMainRequest())
	if err != nil {
		t.Fatal(err)
	}
	hid := res.Handoff.ID

	_, err = svc.CompleteHandoff(hid, MockOwnerAlice)
	var pe *PendingError
	if !errors.As(err, &pe) {
		t.Fatalf("期望 PendingError，实际 %v", err)
	}
	if len(pe.ItemIDs) != 6 {
		t.Fatalf("阻塞项 = %v，期望全部 6 项", pe.ItemIDs)
	}

	if _, err := svc.CompleteHandoff(hid, MockProducerLin); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("无关责任人闭环应被拒，实际 %v", err)
	}

	h, err := svc.GetHandoff(hid)
	if err != nil {
		t.Fatal(err)
	}
	confirmAllDutyItems(t, svc, h)

	done, err := svc.CompleteHandoff(hid, MockRecipientBob)
	if err != nil {
		t.Fatalf("全部处理后闭环应成功: %v", err)
	}
	if done.Status != HandoffCompleted || done.CompletedAt == nil {
		t.Fatalf("交接单状态 = %s，期望 completed", done.Status)
	}
	org, _ := svc.Org()
	course, _ := org.CourseByID(MockCourseID)
	if course.OwnerID != MockRecipientBob {
		t.Fatalf("闭环后课程负责人应为 %s，实际 %s", MockRecipientBob, course.OwnerID)
	}
	rec, err := svc.EffectiveRecordFor(MockCourseID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != EffectiveCompleted {
		t.Fatalf("生效记录状态 = %s，期望 completed", rec.Status)
	}

	// 重复闭环幂等返回。
	again, err := svc.CompleteHandoff(hid, MockRecipientBob)
	if err != nil || again.Status != HandoffCompleted {
		t.Fatalf("重复闭环应幂等: %v %+v", err, again)
	}
}

func TestApproveReceiptPersistsAndVerifiesAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Apply(MockMainRequest())
	if err != nil {
		t.Fatal(err)
	}
	ar, err := svc.ApproveItem(res.Handoff.ID, "t-app-1", MockApproverWu, "同意")
	if err != nil {
		t.Fatal(err)
	}
	if ar.Item.Receipt == nil || !ar.Item.Receipt.Verify() {
		t.Fatal("回执缺失或验签失败")
	}
	receiptID := ar.Item.Receipt.ID

	// 重新打开同一存储目录，回执仍在且可验。
	reopened, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := reopened.GetHandoff(res.Handoff.ID)
	if err != nil {
		t.Fatal(err)
	}
	item := h.ItemByID("t-app-1")
	if item.Status != ItemApproved || item.Receipt == nil || item.Receipt.ID != receiptID {
		t.Fatalf("重启后审批状态/回执丢失: %+v", item)
	}
	if !item.Receipt.Verify() {
		t.Fatal("重启后回执哈希验签失败")
	}

	// 重复审批幂等返回同一回执。
	again, err := reopened.ApproveItem(res.Handoff.ID, "t-app-1", MockApproverWu, "重复")
	if err != nil || !again.Replayed || again.Item.Receipt.ID != receiptID {
		t.Fatalf("重复审批应幂等: %v replayed=%v", err, again.Replayed)
	}
}

func TestRevocationReturnsPendingAndKeepsReceipts(t *testing.T) {
	svc := newTestService(t)
	res, err := svc.Apply(MockMainRequest())
	if err != nil {
		t.Fatal(err)
	}
	hid := res.Handoff.ID

	if _, err := svc.ConfirmItem(hid, "t-mat-1", MockProducerLin); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmItem(hid, "t-err-1", MockErrataZhou); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveItem(hid, "t-app-1", MockApproverWu, "同意大纲"); err != nil {
		t.Fatal(err)
	}

	rev, err := svc.RevokeUser(MockAdminHR, MockRecipientBob)
	if err != nil {
		t.Fatalf("RevokeUser: %v", err)
	}
	if len(rev.Steps) != len(RevocationOrder) {
		t.Fatalf("鲍迪持有全部 %d 项权限，应回收 %d 步，实际 %d",
			len(RevocationOrder), len(RevocationOrder), len(rev.Steps))
	}
	for i, step := range rev.Steps {
		if step.Permission != RevocationOrder[i] {
			t.Errorf("第 %d 步权限 = %s，期望顺序 %s", i+1, step.Permission, RevocationOrder[i])
		}
		if step.Seq != i+1 || step.OrderIndex != i {
			t.Errorf("第 %d 步序号/顺序位错误: seq=%d order=%d", i+1, step.Seq, step.OrderIndex)
		}
	}
	wantReturned := map[string]bool{"t-mat-2": true, "t-err-2": true, "t-app-2": true}
	if len(rev.Returns) != len(wantReturned) {
		t.Fatalf("自动退回 %d 项，期望 %d", len(rev.Returns), len(wantReturned))
	}
	for _, r := range rev.Returns {
		if !wantReturned[r.ItemID] {
			t.Errorf("意外退回事项 %s", r.ItemID)
		}
		if r.ReturnedTo != MockOwnerAlice {
			t.Errorf("退回目标 = %s，期望 %s", r.ReturnedTo, MockOwnerAlice)
		}
	}
	if len(rev.AffectedHandoffs) != 1 || rev.AffectedHandoffs[0] != hid {
		t.Fatalf("受影响交接单 = %v，期望 [%s]", rev.AffectedHandoffs, hid)
	}

	h, err := svc.GetHandoff(hid)
	if err != nil {
		t.Fatal(err)
	}
	if h.Status != HandoffReturned {
		t.Fatalf("交接单状态 = %s，期望 returned", h.Status)
	}
	if len(h.PendingItems()) != 0 {
		t.Fatal("退回后不应再有 pending 事项")
	}
	checks := map[string]ItemStatus{
		"t-mat-1": ItemConfirmed, // 已确认保持
		"t-err-1": ItemConfirmed,
		"t-app-1": ItemApproved, // 审批回执保留
		"t-mat-2": ItemReturned,
		"t-err-2": ItemReturned,
		"t-app-2": ItemReturned,
	}
	for id, want := range checks {
		it := h.ItemByID(id)
		if it.Status != want {
			t.Errorf("事项 %s 状态 = %s，期望 %s", id, it.Status, want)
		}
	}
	receiptItem := h.ItemByID("t-app-1")
	if receiptItem.Receipt == nil || !receiptItem.Receipt.Verify() {
		t.Fatal("已完成审批回执必须保留且验签通过")
	}
	if receiptItem.Receipt.ApproverID != MockApproverWu {
		t.Fatal("回执审批人信息错误")
	}

	rf, err := svc.RevocationFile()
	if err != nil {
		t.Fatal(err)
	}
	if len(rf.Order) != len(RevocationOrder) {
		t.Fatal("JSON 中回收顺序缺失")
	}
	if len(rf.Steps) != len(RevocationOrder) || len(rf.Returns) != 3 {
		t.Fatalf("回收文件步骤/退回记录数量错误: steps=%d returns=%d", len(rf.Steps), len(rf.Returns))
	}
	ef, _ := svc.EffectiveFile()
	if ef.Records[MockCourseID].Status != EffectiveRolledBack {
		t.Fatal("唯一生效记录应标记 rolled_back")
	}
	org, _ := svc.Org()
	bob, _ := org.UserByID(MockRecipientBob)
	if len(bob.Permissions) != 0 {
		t.Fatalf("鲍迪权限应全部回收，剩余 %v", bob.Permissions)
	}

	// 重复回收幂等：无新步骤、无重复退回。
	again, err := svc.RevokeUser(MockAdminHR, MockRecipientBob)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Replayed || len(again.Steps) != 0 || len(again.Returns) != 0 {
		t.Fatalf("重复回收应幂等: replayed=%v steps=%d returns=%d",
			again.Replayed, len(again.Steps), len(again.Returns))
	}
}

func TestRevokingLaneAssigneeDoesNotReturnHandoff(t *testing.T) {
	svc := newTestService(t)
	res, err := svc.Apply(MockMainRequest())
	if err != nil {
		t.Fatal(err)
	}
	rev, err := svc.RevokeUser(MockAdminHR, MockProducerLin)
	if err != nil {
		t.Fatal(err)
	}
	if len(rev.AffectedHandoffs) != 0 {
		t.Fatalf("回收素材责任人权限不应触发接收人交接退回: %v", rev.AffectedHandoffs)
	}
	h, _ := svc.GetHandoff(res.Handoff.ID)
	if h.Status != HandoffActive || len(h.PendingItems()) != 6 {
		t.Fatalf("交接单应仍生效且 6 项待确认，status=%s pending=%d", h.Status, len(h.PendingItems()))
	}
}

func TestNoTempFilesLeftAfterWrites(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Apply(MockMainRequest()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RevokeUser(MockAdminHR, MockRecipientCarol); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(svc.Store().Dir())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if matched, _ := filepath.Match(".*.tmp-*", e.Name()); matched || filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("残留临时文件: %s", e.Name())
		}
	}
}
