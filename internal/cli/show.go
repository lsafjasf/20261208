package cli

import (
	"encoding/json"
	"fmt"

	"nlqlineage/internal/pipeline"
)

// ShowLineages 打印当前账本投影，便于人工核对版本坐标与撤回状态。
func ShowLineages(dataDir string) error {
	svc, err := pipeline.OpenService(dataDir)
	if err != nil {
		return err
	}
	for _, id := range svc.Lineages() {
		state, err := svc.Lineage(id)
		if err != nil {
			return err
		}
		raw, err := json.MarshalIndent(state, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
	}
	return nil
}
