package handover

import (
	"errors"
	"testing"
)

func TestSplitTasksThreeResponsibilityLanes(t *testing.T) {
	req := MockMainRequest()
	plan, err := SplitTasks(req, MockOrg())
	if err != nil {
		t.Fatalf("SplitTasks 返回错误: %v", err)
	}
	if len(plan.Lanes) != 3 {
		t.Fatalf("期望 3 条职责泳道，实际 %d", len(plan.Lanes))
	}
	wantOrder := []DutyCategory{DutyMaterial, DutyErrata, DutyApproval}
	wantAssignee := map[DutyCategory]string{
		DutyMaterial: MockProducerLin,
		DutyErrata:   MockErrataZhou,
		DutyApproval: MockApproverWu,
	}
	wantCount := map[DutyCategory]int{DutyMaterial: 2, DutyErrata: 2, DutyApproval: 2}
	for i, lane := range plan.Lanes {
		if lane.Category != wantOrder[i] {
			t.Errorf("泳道 %d 分类 = %s，期望 %s", i, lane.Category, wantOrder[i])
		}
		if lane.AssigneeID != wantAssignee[lane.Category] {
			t.Errorf("泳道 %s 责任人 = %s，期望 %s", lane.Category, lane.AssigneeID, wantAssignee[lane.Category])
		}
		if len(lane.ItemIDs) != wantCount[lane.Category] {
			t.Errorf("泳道 %s 事项数 = %d，期望 %d", lane.Category, len(lane.ItemIDs), wantCount[lane.Category])
		}
	}
	if len(plan.Items) != 6 {
		t.Fatalf("拆分后事项数 = %d，期望 6", len(plan.Items))
	}
	for _, item := range plan.Items {
		if item.Status != ItemPending {
			t.Errorf("事项 %s 初始状态 = %s，期望 pending", item.ID, item.Status)
		}
		if item.AssigneeID == req.ToID {
			t.Errorf("事项 %s 被整包指派给接收人 %s", item.ID, req.ToID)
		}
		if item.ResponsibleRole == "" || item.LaneName == "" {
			t.Errorf("事项 %s 缺少职责路由", item.ID)
		}
	}
}

func TestSplitTasksRejectsUnknownDuty(t *testing.T) {
	req := HandoffRequest{
		CourseID: MockCourseID,
		FromID:   MockOwnerAlice,
		ToID:     MockRecipientBob,
		Tasks: []WorkTask{{
			ID: "t-x", Category: DutyCategory("unknown-duty"), Title: "未分类事项",
		}},
	}
	_, err := SplitTasks(req, MockOrg())
	if !errors.Is(err, ErrUnknownDuty) {
		t.Fatalf("期望 ErrUnknownDuty，实际 %v", err)
	}
}

func TestSplitTasksRejectsEmptyAndDuplicate(t *testing.T) {
	org := MockOrg()
	if _, err := SplitTasks(HandoffRequest{}, org); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("空请求期望 ErrInvalidRequest，实际 %v", err)
	}
	req := MockMainRequest()
	req.Tasks = append(req.Tasks, req.Tasks[0])
	_, err := SplitTasks(req, org)
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("重复事项 ID 期望 ErrInvalidRequest，实际 %v", err)
	}
}

func TestLaneCatalogMatchesPromptOrder(t *testing.T) {
	if LaneCatalog[0].Category != DutyMaterial || LaneCatalog[0].LaneName != "未做素材" {
		t.Errorf("第一条泳道应为未做素材，实际 %+v", LaneCatalog[0])
	}
	if LaneCatalog[1].Category != DutyErrata || LaneCatalog[1].LaneName != "待处理勘误" {
		t.Errorf("第二条泳道应为待处理勘误，实际 %+v", LaneCatalog[1])
	}
	if LaneCatalog[2].Category != DutyApproval || LaneCatalog[2].LaneName != "审批事项" {
		t.Errorf("第三条泳道应为审批事项，实际 %+v", LaneCatalog[2])
	}
}

func TestAuthorizeScopeMatrix(t *testing.T) {
	org := MockOrg()
	alice, _ := org.UserByID(MockOwnerAlice)
	bob, _ := org.UserByID(MockRecipientBob)
	lin, _ := org.UserByID(MockProducerLin)
	course, _ := org.CourseByID(MockCourseID)

	if err := Authorize(OpApplyHandoff, alice, AuthContext{Course: course, Recipient: bob}); err != nil {
		t.Errorf("原负责人交接应通过: %v", err)
	}
	if err := Authorize(OpApplyHandoff, lin, AuthContext{Course: course, Recipient: bob}); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("非课程负责人发起应被拒，实际 %v", err)
	}
	wrongCourse := *course
	wrongCourse.OwnerID = MockRecipientBob
	if err := Authorize(OpApplyHandoff, alice, AuthContext{Course: &wrongCourse, Recipient: bob}); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("非当前 owner 发起应被拒，实际 %v", err)
	}
	if err := Authorize(OpApplyHandoff, alice, AuthContext{Course: course, Recipient: alice}); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("向自己交接应被拒，实际 %v", err)
	}

	matItem := &HandoffItem{ID: "t-mat-1", Category: DutyMaterial, AssigneeID: MockProducerLin}
	if err := Authorize(OpConfirmItem, lin, AuthContext{Handoff: &Handoff{}, Item: matItem}); err != nil {
		t.Errorf("素材责任人确认应通过: %v", err)
	}
	if err := Authorize(OpConfirmItem, bob, AuthContext{Handoff: &Handoff{}, Item: matItem}); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("接收人不能整包确认素材事项，实际 %v", err)
	}
	appItem := &HandoffItem{ID: "t-app-1", Category: DutyApproval, AssigneeID: MockApproverWu}
	wu, _ := org.UserByID(MockApproverWu)
	if err := Authorize(OpApproveItem, wu, AuthContext{Handoff: &Handoff{}, Item: appItem}); err != nil {
		t.Errorf("审批人签发应通过: %v", err)
	}
	if err := Authorize(OpConfirmItem, wu, AuthContext{Handoff: &Handoff{}, Item: appItem}); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("审批事项不能走普通确认，实际 %v", err)
	}
	hr, _ := org.UserByID(MockAdminHR)
	if err := Authorize(OpRevoke, hr, AuthContext{}); err != nil {
		t.Errorf("管理员回收应通过: %v", err)
	}
	if err := Authorize(OpRevoke, bob, AuthContext{}); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("非管理员回收应被拒，实际 %v", err)
	}
}

func TestItemStateMachine(t *testing.T) {
	if !CanTransitionItem(ItemPending, ItemReturned) {
		t.Error("pending -> returned 应合法")
	}
	if CanTransitionItem(ItemApproved, ItemPending) {
		t.Error("已审批回执不可回退")
	}
	if CanTransitionItem(ItemReturned, ItemConfirmed) {
		t.Error("已退回事项不可再确认")
	}
}
