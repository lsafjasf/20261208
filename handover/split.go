package handover

import "fmt"

// LaneSpec 定义一条职责泳道的分类、中文名与责任角色。
type LaneSpec struct {
	Category        DutyCategory
	LaneName        string
	ResponsibleRole string
}

// LaneCatalog 是课程负责人交接的三条职责泳道，顺序即展示/处理顺序：
// 未做素材 -> 待处理勘误 -> 审批事项。
var LaneCatalog = []LaneSpec{
	{DutyMaterial, "未做素材", "material_producer"},
	{DutyErrata, "待处理勘误", "errata_editor"},
	{DutyApproval, "审批事项", "approver"},
}

// laneSpecByCategory 按分类查找泳道定义。
func laneSpecByCategory(c DutyCategory) (LaneSpec, bool) {
	for _, spec := range LaneCatalog {
		if spec.Category == c {
			return spec, true
		}
	}
	return LaneSpec{}, false
}

// SplitPlan 是拆分结果：三条泳道 + 带职责路由的事项。
type SplitPlan struct {
	Lanes []Lane
	Items []HandoffItem
}

// SplitTasks 把原始事项按职责拆开并路由到名册中对应角色的责任人。
// 任何未知职责分类都会返回 ErrUnknownDuty，杜绝“整包推给接收人”。
func SplitTasks(req HandoffRequest, org *Org) (*SplitPlan, error) {
	if org == nil {
		return nil, fmt.Errorf("%w: 组织名册为空", ErrInvalidRequest)
	}
	if len(req.Tasks) == 0 {
		return nil, fmt.Errorf("%w: 交接事项为空", ErrInvalidRequest)
	}

	plan := &SplitPlan{
		Lanes: make([]Lane, 0, len(LaneCatalog)),
		Items: make([]HandoffItem, 0, len(req.Tasks)),
	}
	laneIndex := make(map[DutyCategory]*Lane)
	for _, spec := range LaneCatalog {
		lane := Lane{
			Category:        spec.Category,
			Name:            spec.LaneName,
			ResponsibleRole: spec.ResponsibleRole,
			ItemIDs:         []string{},
		}
		assignee, ok := org.UserWithRole(spec.ResponsibleRole)
		if !ok {
			return nil, fmt.Errorf("%w: 职责角色 %s 没有在岗责任人", ErrBulkPackage, spec.ResponsibleRole)
		}
		lane.AssigneeID = assignee.ID
		plan.Lanes = append(plan.Lanes, lane)
		laneIndex[spec.Category] = &plan.Lanes[len(plan.Lanes)-1]
	}

	seen := make(map[string]bool, len(req.Tasks))
	for _, task := range req.Tasks {
		if task.ID == "" {
			return nil, fmt.Errorf("%w: 存在缺少 ID 的事项", ErrInvalidRequest)
		}
		if seen[task.ID] {
			return nil, fmt.Errorf("%w: 事项 ID 重复 %s", ErrInvalidRequest, task.ID)
		}
		seen[task.ID] = true
		spec, ok := laneSpecByCategory(task.Category)
		if !ok {
			return nil, fmt.Errorf("%w: 事项 %s 分类 %q 不属于素材/勘误/审批",
				ErrUnknownDuty, task.ID, task.Category)
		}
		lane := laneIndex[task.Category]
		assigneeID := lane.AssigneeID
		if task.Role != "" {
			// 允许 mock 指定具体责任角色，但必须能在名册中找到在岗用户。
			u, ok := org.UserWithRole(task.Role)
			if !ok {
				return nil, fmt.Errorf("%w: 事项 %s 指定角色 %s 无责任人",
					ErrBulkPackage, task.ID, task.Role)
			}
			assigneeID = u.ID
		}
		item := HandoffItem{
			ID:              task.ID,
			Category:        task.Category,
			LaneName:        spec.LaneName,
			Title:           task.Title,
			Detail:          task.Detail,
			ResponsibleRole: spec.ResponsibleRole,
			AssigneeID:      assigneeID,
			Status:          ItemPending,
		}
		plan.Items = append(plan.Items, item)
		lane.ItemIDs = append(lane.ItemIDs, task.ID)
	}

	if err := validateSplitNotBulk(req, plan); err != nil {
		return nil, err
	}
	return plan, nil
}

// validateSplitNotBulk 强制“按职责拆开”不变量：
// 每个事项都有明确的职责角色与责任人，且责任人不是接收人本人
// （接收人只承担课程负责人的统筹职责，不接收整包事务）。
func validateSplitNotBulk(req HandoffRequest, plan *SplitPlan) error {
	if len(plan.Lanes) != len(LaneCatalog) {
		return fmt.Errorf("%w: 泳道数量不正确", ErrBulkPackage)
	}
	for i := range plan.Items {
		it := &plan.Items[i]
		if it.ResponsibleRole == "" || it.AssigneeID == "" {
			return fmt.Errorf("%w: 事项 %s 缺少职责路由", ErrBulkPackage, it.ID)
		}
		if it.AssigneeID == req.ToID {
			return fmt.Errorf("%w: 事项 %s 被整包指派给接收人 %s",
				ErrBulkPackage, it.ID, req.ToID)
		}
	}
	return nil
}
