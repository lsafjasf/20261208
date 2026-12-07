package groupdep

import "fmt"

// BuildVerifyReport 基于目录下 JSON 台账计算门禁结果。
// 阻塞来源按固定顺序：未处置依赖项 → 待确认移交 → 仍阻塞的原权限去向。
func BuildVerifyReport(c *Checklist, d *DispositionLedger, t *TransferLedger, p *PermissionDestinationLedger, n *NotificationLedger) *VerifyReport {
	disp := dispositionIndex(d)
	report := &VerifyReport{
		StudentID: c.StudentID,
		Blockers:  []Blocker{},
	}

	for _, it := range c.Items {
		report.TotalItems++
		dp, resolved := disp[it.ID]
		if !resolved {
			report.Blockers = append(report.Blockers, Blocker{
				Code:    "unresolved-item",
				Message: fmt.Sprintf("依赖项 %s 尚未作出 保留/归档/移交 处置（%s《%s》）", it.ID, it.ResourceType, it.ResourceID),
				ItemID:  it.ID,
			})
			continue
		}
		report.ResolvedItems++
		switch dp.Action {
		case "keep":
			report.KeepCount++
			if it.SnapshotStatus == "completed" {
				report.CompletedPreserved++
			}
		case "archive":
			report.ArchiveCount++
		case "transfer":
			report.TransferCount++
		}
	}

	for _, tr := range t.Transfers {
		switch tr.Status {
		case "confirmed":
			report.ConfirmedTransfers++
		default:
			report.PendingTransfers++
			report.Blockers = append(report.Blockers, Blocker{
				Code:       "transfer-pending",
				Message:    fmt.Sprintf("移交 %s（%s %s → %s）尚未被接收人确认，JSON 中继续阻塞", tr.ID, tr.ResourceType, tr.ResourceID, tr.ToMemberID),
				ItemID:     tr.ItemID,
				TransferID: tr.ID,
			})
		}
	}

	for _, pd := range p.Destinations {
		if pd.Blocking {
			report.BlockingDestinations++
			report.Blockers = append(report.Blockers, Blocker{
				Code: "permission-destination-blocking",
				Message: fmt.Sprintf("原权限去向 %s（%s %s 的 %s → %s）仍在 JSON 中阻塞",
					pd.ID, pd.ResourceType, pd.ResourceID, pd.Role, pd.Resolution),
				ItemID: pd.ItemID,
			})
		}
	}

	report.NotificationCount = len(n.Notifications)
	if len(report.Blockers) == 0 {
		report.Result = "PASS"
	} else {
		report.Result = "BLOCKED"
	}
	return report
}
