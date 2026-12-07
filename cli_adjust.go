package decisionchain

import (
	"fmt"
	"io"
)

func cmdAdjust(args []string, stdout io.Writer) (int, error) {
	flags := parseFlags(args)
	if len(flags.positional) == 0 || flags.positional[0] != "action" {
		return 2, fmt.Errorf("用法: decisionchain adjust action -dir D -action ACT-ID -field dueAt|dueBasis -value 新值 -actor 操作人 -reason 原因 -basis 依据 [-evidence EV-ID] [-id ADJ-ID] [-at RFC3339]")
	}
	dataset, err := loadDataset(flags)
	if err != nil {
		return 1, err
	}
	request := AdjustActionRequest{
		ID:         flags.get("id", ""),
		At:         flags.get("at", ""),
		Actor:      flags.get("actor", ""),
		ActionID:   flags.get("action", ""),
		Field:      flags.get("field", ""),
		NewValue:   flags.get("value", ""),
		Reason:     flags.get("reason", ""),
		Basis:      flags.get("basis", ""),
		EvidenceID: flags.get("evidence", ""),
		LinkNote:   flags.get("link-note", ""),
	}
	result, err := ApplyActionAdjustment(dataset, request, currentTime())
	if err != nil {
		return 1, err
	}
	if err := SaveDataset(flags.get("dir", DefaultDataDir), dataset); err != nil {
		return 1, err
	}
	if out := flags.get("out", ""); out != "" {
		if err := WriteJSONFile(out, result); err != nil {
			return 1, err
		}
		fmt.Fprintf(stdout, "已记录人工调整 %s 并写入 %s；结果 JSON：%s\n", result.Adjustment.ID, flags.get("dir", DefaultDataDir), out)
		return 0, nil
	}
	fmt.Fprintf(stdout, "已记录人工调整 %s：行动 %s 的 %s 已更新，旧值保留在调整/历史/变更中。\n",
		result.Adjustment.ID, result.Adjustment.EntityID, result.Adjustment.Field)
	if result.Link != nil {
		fmt.Fprintf(stdout, "已追加证据连接 %s：%s -> %s\n", result.Link.ID, result.Link.FromID, result.Link.ToID)
	}
	return 0, nil
}
