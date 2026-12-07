package decisionchain

import (
	"fmt"
	"io"
)

func cmdImpact(args []string, stdout io.Writer) (int, error) {
	flags := parseFlags(args)
	dataset, err := loadDataset(flags)
	if err != nil {
		return 1, err
	}
	idx := BuildIndex(dataset)
	revocationID := flags.get("revocation", "")
	decisionID := flags.get("decision", "")
	if revocationID == "" && decisionID == "" {
		return 2, fmt.Errorf("impact 需要 -decision DEC-ID 或 -revocation REV-ID")
	}

	var revocation *Revocation
	if revocationID != "" {
		revocation = idx.Revocations[revocationID]
		if revocation == nil {
			return 1, fmt.Errorf("撤销记录 %s 不存在", revocationID)
		}
	} else {
		for i := range dataset.Revocations {
			if dataset.Revocations[i].DecisionID == decisionID {
				revocation = &dataset.Revocations[i]
				break
			}
		}
		if revocation == nil {
			return 1, fmt.Errorf("决定 %s 没有关联撤销记录", decisionID)
		}
	}
	checks := buildRevocationChecks(dataset, idx)
	var selected *RevocationCheck
	for i := range checks {
		if checks[i].RevocationID == revocation.ID {
			selected = &checks[i]
			break
		}
	}
	if selected == nil {
		impact := AnalyzeRevocation(idx, *revocation)
		selected = &RevocationCheck{RevocationID: revocation.ID, DecisionID: revocation.DecisionID, Impact: impact, OK: true, Issues: []Issue{}}
	}
	out := flags.get("out", "")
	if out == "" {
		return 0, emitJSON(stdout, selected)
	}
	if err := WriteJSONFile(out, selected); err != nil {
		return 1, err
	}
	fmt.Fprint(stdout, RenderImpactText(*selected))
	fmt.Fprintf(stdout, "\n影响分析 JSON 已写入 %s\n", out)
	return boolExitCode(selected.OK), nil
}
