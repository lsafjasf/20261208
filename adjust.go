package decisionchain

import (
	"fmt"
	"strings"
	"time"
)

type AdjustActionRequest struct {
	ID         string
	At         string
	Actor      string
	ActionID   string
	Field      string
	NewValue   string
	Reason     string
	Basis      string
	EvidenceID string
	LinkNote   string
}

type AdjustResult struct {
	Adjustment Adjustment `json:"adjustment"`
	Change     Change     `json:"change"`
	Link       *Link      `json:"link,omitempty"`
	LinkChange *Change    `json:"linkChange,omitempty"`
}

// ApplyActionAdjustment records a manual field adjustment without deleting
// the old value. It appends an adjustment, change event and action history
// entry; an optional evidence edge connects the new deadline basis to JSON.
func ApplyActionAdjustment(dataset *Dataset, request AdjustActionRequest, now time.Time) (*AdjustResult, error) {
	if request.Field != "dueAt" && request.Field != "dueBasis" {
		return nil, fmt.Errorf("adjust action -field 仅支持 dueAt 或 dueBasis，收到 %q", request.Field)
	}
	if strings.TrimSpace(request.Actor) == "" || strings.TrimSpace(request.ActionID) == "" || strings.TrimSpace(request.NewValue) == "" || strings.TrimSpace(request.Reason) == "" || strings.TrimSpace(request.Basis) == "" {
		return nil, fmt.Errorf("人工调整必须提供 actor、action、value、reason 和 basis")
	}
	var action *Action
	for i := range dataset.Actions {
		if dataset.Actions[i].ID == request.ActionID {
			action = &dataset.Actions[i]
			break
		}
	}
	if action == nil {
		return nil, fmt.Errorf("行动 %s 不存在", request.ActionID)
	}

	at := now
	atText := formatTimestamp(now)
	if strings.TrimSpace(request.At) != "" {
		parsed, err := parseTimestamp(request.At)
		if err != nil {
			return nil, err
		}
		at = parsed
		atText = formatTimestamp(at)
	}
	if request.Field == "dueAt" {
		if _, err := parseTimestamp(request.NewValue); err != nil {
			return nil, fmt.Errorf("dueAt 新值必须是 RFC3339 时间：%w", err)
		}
	}

	adjustmentID := strings.TrimSpace(request.ID)
	if adjustmentID == "" {
		adjustmentID = fmt.Sprintf("ADJ-%s-A%03d", at.UTC().Format("20060102T150405Z"), len(dataset.Adjustments)+1)
	}
	if findAdjustment(dataset, adjustmentID) != nil {
		return nil, fmt.Errorf("调整 ID %s 已存在", adjustmentID)
	}
	changeID := "CHG-" + strings.TrimPrefix(adjustmentID, "ADJ-")
	if findChange(dataset, changeID) != nil {
		return nil, fmt.Errorf("变更 ID %s 已存在", changeID)
	}

	oldValue := ""
	switch request.Field {
	case "dueAt":
		oldValue = action.DueAt
		action.DueAt = request.NewValue
	case "dueBasis":
		oldValue = action.DueBasis
		action.DueBasis = request.NewValue
	}

	adjustment := Adjustment{
		ID:         adjustmentID,
		At:         atText,
		Actor:      request.Actor,
		EntityType: "action",
		EntityID:   action.ID,
		Field:      request.Field,
		OldValue:   oldValue,
		NewValue:   request.NewValue,
		Reason:     request.Reason,
		Basis:      request.Basis,
	}
	dataset.Adjustments = append(dataset.Adjustments, adjustment)

	change := Change{
		ID:         changeID,
		At:         atText,
		Kind:       "manual_adjustment",
		EntityType: "action",
		EntityID:   action.ID,
		OldValue:   oldValue,
		NewValue:   request.NewValue,
		Reason:     request.Reason,
		Actor:      request.Actor,
		TriggerID:  adjustment.ID,
	}
	dataset.Changes = append(dataset.Changes, change)

	action.History = append(action.History, ActionHistoryEntry{
		At:     atText,
		To:     action.Status,
		Reason: fmt.Sprintf("人工调整 %s：%s -> %s；依据：%s", request.Field, oldValue, request.NewValue, request.Basis),
		Actor:  request.Actor,
		RefID:  adjustment.ID,
	})

	result := &AdjustResult{Adjustment: adjustment, Change: change}
	if strings.TrimSpace(request.EvidenceID) != "" {
		evidence := findEvidence(dataset, request.EvidenceID)
		if evidence == nil {
			return nil, fmt.Errorf("依据证据 %s 不存在", request.EvidenceID)
		}
		linkID := "LNK-" + strings.TrimPrefix(adjustmentID, "ADJ-")
		if findLink(dataset, linkID) != nil {
			return nil, fmt.Errorf("连接 ID %s 已存在", linkID)
		}
		note := request.LinkNote
		if note == "" {
			note = "人工调整后新增的行动截止依据证据连接"
		}
		link := Link{
			ID:        linkID,
			Kind:      "action_deadline_basis_evidence",
			FromType:  "action",
			FromID:    action.ID,
			ToType:    "evidence",
			ToID:      evidence.ID,
			CreatedAt: atText,
			CreatedBy: request.Actor,
			Note:      note,
		}
		dataset.Links = append(dataset.Links, link)
		linkChangeID := "CHG-LINK-" + strings.TrimPrefix(adjustmentID, "ADJ-")
		if findChange(dataset, linkChangeID) != nil {
			return nil, fmt.Errorf("变更 ID %s 已存在", linkChangeID)
		}
		linkChange := Change{
			ID:         linkChangeID,
			At:         atText,
			Kind:       "link_added",
			EntityType: "link",
			EntityID:   link.ID,
			NewValue:   link.Kind,
			Reason:     note,
			Actor:      request.Actor,
			TriggerID:  adjustment.ID,
		}
		dataset.Changes = append(dataset.Changes, linkChange)
		result.Link = &link
		result.LinkChange = &linkChange
	}
	return result, nil
}

func findAdjustment(dataset *Dataset, id string) *Adjustment {
	for i := range dataset.Adjustments {
		if dataset.Adjustments[i].ID == id {
			return &dataset.Adjustments[i]
		}
	}
	return nil
}

func findChange(dataset *Dataset, id string) *Change {
	for i := range dataset.Changes {
		if dataset.Changes[i].ID == id {
			return &dataset.Changes[i]
		}
	}
	return nil
}

func findEvidence(dataset *Dataset, id string) *Evidence {
	for i := range dataset.Evidence {
		if dataset.Evidence[i].ID == id {
			return &dataset.Evidence[i]
		}
	}
	return nil
}

func findLink(dataset *Dataset, id string) *Link {
	for i := range dataset.Links {
		if dataset.Links[i].ID == id {
			return &dataset.Links[i]
		}
	}
	return nil
}
