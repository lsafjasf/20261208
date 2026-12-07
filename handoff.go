package groupdep

import (
	"errors"
	"fmt"
)

func (c *CLI) cmdResolve(st *Store, a cliArgs) error {
	if len(a.positional) == 0 {
		return errors.New("用法: resolve keep|archive ID [ID...] | resolve transfer ID -to ID [-key KEY]")
	}
	mode := a.positional[0]
	switch mode {
	case "keep", "archive":
		return c.resolveKeepArchive(st, a, mode)
	case "transfer":
		return c.resolveTransfer(st, a)
	default:
		return fmt.Errorf("未知处置动作 %s（支持 keep/archive/transfer）", mode)
	}
}

// conflictLabel 把处置动作翻译成冲突提示里的目标动作措辞。
func conflictLabel(action string) string {
	if action == "transfer" {
		return "移交"
	}
	return action
}

func (c *CLI) resolveKeepArchive(st *Store, a cliArgs, mode string) error {
	now := a.now()
	checklist, err := st.LoadChecklist()
	if err != nil {
		return err
	}
	mock, err := st.LoadMock()
	if err != nil {
		return err
	}
	disps, err := st.LoadDispositions()
	if err != nil {
		return err
	}
	dests, err := st.LoadDestinations()
	if err != nil {
		return err
	}
	dispIndex := dispositionIndex(disps)

	ids := a.positional[1:]
	if len(ids) == 0 {
		return fmt.Errorf("resolve %s 至少需要一个依赖项 ID", mode)
	}
	for _, id := range ids {
		item := findItem(checklist, id)
		if item == nil {
			return fmt.Errorf("未知依赖项 %s", id)
		}
		if existing, ok := dispIndex[id]; ok && existing.Action != mode {
			return fmt.Errorf("依赖项 %s 已按 %s 处置，不能改为 %s", id, existing.Action, conflictLabel(mode))
		}
		if _, already := dispIndex[id]; !already {
			disps.Items = append(disps.Items, Disposition{
				ItemID:         id,
				Action:         mode,
				ResourceType:   item.ResourceType,
				ResourceID:     item.ResourceID,
				SnapshotStatus: item.SnapshotStatus,
				At:             now,
			})
		}
		// 只有带原权限/归属的依赖项才有 PD 去向记录；依赖边/引用边的
		// 保留不产生新的权限去向，避免台账出现空壳记录。
		if item.OriginalGrant != nil {
			upsertDestination(dests, id, func(pd *PermissionDestination) {
				pd.State = "resolved"
				pd.Blocking = false
				pd.UpdatedAt = now
				if mode == "keep" {
					pd.Kind = "retained"
					pd.Resolution = "原地保留"
				} else {
					pd.Kind = "archived"
					pd.Resolution = "归档并保留原权限"
					if item.ResourceType == "note" {
						if n, ok := mock.Note(item.ResourceID); ok {
							pd.ACLSnapshot = append([]ACLGrant(nil), n.ACL...)
						}
					}
				}
			})
		}
		if mode == "keep" {
			fmt.Fprintf(c.out, "KEEP  %s：依赖关系与原权限原地保留（%s）\n", id, now)
		} else {
			fmt.Fprintf(c.out, "ARCHIVE %s：材料已归档，ACL 原权限快照写入 permission-destinations.json，写操作冻结（%s）\n", id, now)
		}
	}
	if err := st.SaveJSON(fileDispositions, disps); err != nil {
		return err
	}
	if err := st.SaveJSON(fileDestinations, dests); err != nil {
		return err
	}
	return nil
}

func (c *CLI) resolveTransfer(st *Store, a cliArgs) error {
	now := a.now()
	if len(a.positional) < 2 {
		return errors.New("用法: resolve transfer ID -to ID [-key KEY]")
	}
	itemID := a.positional[1]
	to := a.values["to"]
	if to == "" {
		return errors.New("移交必须用 -to 指定接收人")
	}
	key := a.values["key"]
	if key == "" {
		key = autoTransferKey(itemID, to)
	}

	checklist, err := st.LoadChecklist()
	if err != nil {
		return err
	}
	mock, err := st.LoadMock()
	if err != nil {
		return err
	}
	if _, ok := mock.Member(to); !ok {
		return fmt.Errorf("未知成员 %s", to)
	}
	item := findItem(checklist, itemID)
	if item == nil {
		return fmt.Errorf("未知依赖项 %s", itemID)
	}
	if item.OriginalGrant == nil {
		return fmt.Errorf("依赖项 %s 没有可移交的原权限/归属", itemID)
	}

	transfers, err := st.LoadTransfers()
	if err != nil {
		return err
	}
	// 幂等键优先：同一移交请求重复提交直接返回既有单据，不新增通知/删除/移动。
	for i := range transfers.Transfers {
		tr := &transfers.Transfers[i]
		if tr.IdempotencyKey == key {
			tr.DuplicateSubmissions++
			if err := st.SaveJSON(fileTransfers, transfers); err != nil {
				return err
			}
			fmt.Fprintf(c.out, "DUPLICATE 同一移交请求 %s（键 %s）重复提交：返回既有请求，未重复通知、未重复删除。\n", tr.ID, key)
			return nil
		}
	}

	disps, err := st.LoadDispositions()
	if err != nil {
		return err
	}
	if existing, ok := dispositionIndex(disps)[itemID]; ok && existing.Action != "transfer" {
		return fmt.Errorf("依赖项 %s 已按 %s 处置，不能改为移交", itemID, existing.Action)
	}

	trID := transferID(key)
	tr := Transfer{
		ID:              trID,
		IdempotencyKey:  key,
		ItemID:          itemID,
		ResourceType:    item.ResourceType,
		ResourceID:      item.ResourceID,
		FromMemberID:    item.StudentID,
		ToMemberID:      to,
		Role:            item.OriginalGrant.Role,
		Status:          "pending",
		CreatedAt:       now,
		NotificationIDs: []string{},
		Applied:         false,
	}

	notifs, err := st.LoadNotifications()
	if err != nil {
		return err
	}
	nkey := requestedNotifKey(trID, to)
	nid := notificationID(nkey)
	noun := "任务"
	if item.ResourceType == "note" {
		noun = "共享笔记"
	}
	ntf := Notification{
		ID:          nid,
		Key:         nkey,
		Kind:        "transfer-requested",
		RecipientID: to,
		TransferID:  trID,
		Message: fmt.Sprintf("移交请求 %s：%s 的%s《%s》请你确认。确认完成前你仅有查看权限，不能代办。",
			trID, tr.FromMemberID, noun, item.ResourceTitle),
		CreatedAt: now,
	}
	if !notificationKeyExists(notifs, nkey) {
		notifs.Notifications = append(notifs.Notifications, ntf)
		tr.NotificationIDs = append(tr.NotificationIDs, nid)
		if err := st.SaveJSON(fileNotifications, notifs); err != nil {
			return err
		}
	}

	transfers.Transfers = append(transfers.Transfers, tr)
	if err := st.SaveJSON(fileTransfers, transfers); err != nil {
		return err
	}

	disps.Items = append(disps.Items, Disposition{
		ItemID:         itemID,
		Action:         "transfer",
		ResourceType:   item.ResourceType,
		ResourceID:     item.ResourceID,
		SnapshotStatus: item.SnapshotStatus,
		TransferID:     trID,
		At:             now,
	})
	if err := st.SaveJSON(fileDispositions, disps); err != nil {
		return err
	}

	dests, err := st.LoadDestinations()
	if err != nil {
		return err
	}
	upsertDestination(dests, itemID, func(pd *PermissionDestination) {
		pd.State = "resolved"
		pd.Kind = "transferred"
		pd.Resolution = fmt.Sprintf("移交 %s（%s）待确认", to, trID)
		pd.Blocking = true
		pd.TransferID = trID
		pd.UpdatedAt = now
	})
	if err := st.SaveJSON(fileDestinations, dests); err != nil {
		return err
	}

	fmt.Fprintf(c.out, "TRANSFER %s → 接收人 %s：请求 %s 已创建并通知；确认前接收人仅可查看。\n", itemID, to, trID)
	return nil
}

func (c *CLI) cmdConfirm(st *Store, a cliArgs) error {
	trID := a.values["transfer"]
	actor := a.values["as"]
	if trID == "" || actor == "" {
		return errors.New("用法: confirm -transfer TR-ID -as 成员ID")
	}
	transfers, err := st.LoadTransfers()
	if err != nil {
		return err
	}
	var tr *Transfer
	for i := range transfers.Transfers {
		if transfers.Transfers[i].ID == trID {
			tr = &transfers.Transfers[i]
			break
		}
	}
	if tr == nil {
		return fmt.Errorf("未知移交请求 %s", trID)
	}
	// 接收人校验先于幂等确认：非接收人即使单据已确认也被拒绝。
	if actor != tr.ToMemberID {
		return fmt.Errorf("只有移交接收人本人可以确认该移交: 请求接收人是 %s", tr.ToMemberID)
	}
	if tr.Status == "confirmed" {
		fmt.Fprintf(c.out, "移交 %s 此前已确认：重复确认幂等返回，不重复移动权限/通知/删除。\n", trID)
		return nil
	}

	now := a.now()
	tr.Status = "confirmed"
	tr.ConfirmedAt = now
	tr.ConfirmedBy = actor
	tr.Applied = true

	dests, err := st.LoadDestinations()
	if err != nil {
		return err
	}
	upsertDestination(dests, tr.ItemID, func(pd *PermissionDestination) {
		pd.State = "resolved"
		pd.Kind = "transferred"
		pd.Resolution = fmt.Sprintf("移交 %s（%s）已确认", tr.ToMemberID, tr.ID)
		pd.Blocking = false
		pd.TransferID = tr.ID
		pd.UpdatedAt = now
	})
	if err := st.SaveJSON(fileDestinations, dests); err != nil {
		return err
	}

	// 确认结果通知小组教师（原权限去向的监督方），按去重键唯一。
	mock, err := st.LoadMock()
	if err != nil {
		return err
	}
	notifs, err := st.LoadNotifications()
	if err != nil {
		return err
	}
	for _, teacher := range mock.Teachers() {
		nkey := confirmedNotifKey(tr.ID, teacher.ID)
		nid := notificationID(nkey)
		if notificationKeyExists(notifs, nkey) {
			continue
		}
		ntf := Notification{
			ID:          nid,
			Key:         nkey,
			Kind:        "transfer-confirmed",
			RecipientID: teacher.ID,
			TransferID:  tr.ID,
			Message: fmt.Sprintf("移交 %s 已由 %s 确认：%s《%s》的原权限已移交给 %s。",
				tr.ID, actor, tr.ResourceType, tr.ResourceID, tr.ToMemberID),
			CreatedAt: now,
		}
		notifs.Notifications = append(notifs.Notifications, ntf)
		tr.NotificationIDs = append(tr.NotificationIDs, nid)
	}
	if err := st.SaveJSON(fileNotifications, notifs); err != nil {
		return err
	}
	if err := st.SaveJSON(fileTransfers, transfers); err != nil {
		return err
	}

	fmt.Fprintf(c.out, "CONFIRMED %s：%s 已确认接收 %s %s；原权限已幂等移动，去向记录解除阻塞。\n",
		tr.ID, actor, tr.ResourceType, tr.ResourceID)
	return nil
}

func findItem(c *Checklist, id string) *DependencyItem {
	for i := range c.Items {
		if c.Items[i].ID == id {
			return &c.Items[i]
		}
	}
	return nil
}

// upsertDestination 在去向台账中按 itemID 找到记录并修改；
// 若台账缺少该追踪键（理论上 withdraw 已初始化），则补一条最小记录。
func upsertDestination(l *PermissionDestinationLedger, itemID string, mutate func(*PermissionDestination)) {
	for i := range l.Destinations {
		if l.Destinations[i].ItemID == itemID {
			mutate(&l.Destinations[i])
			return
		}
	}
	pd := PermissionDestination{ID: "PD-" + itemID, ItemID: itemID}
	mutate(&pd)
	l.Destinations = append(l.Destinations, pd)
}

func notificationKeyExists(l *NotificationLedger, key string) bool {
	for _, n := range l.Notifications {
		if n.Key == key {
			return true
		}
	}
	return false
}
