package decisionchain

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func cmdValidate(args []string, stdout io.Writer) (int, error) {
	flags := parseFlags(args)
	dataset, err := loadDataset(flags)
	if err != nil {
		return 1, err
	}
	report := Validate(dataset, currentTime())
	out := flags.get("out", "")
	if out != "" {
		if err := WriteJSONFile(out, report); err != nil {
			return 1, err
		}
		fmt.Fprint(stdout, RenderValidationText(report))
		fmt.Fprintf(stdout, "\nJSON 校验结果已写入 %s\n", out)
		return boolExitCode(report.OK), nil
	}
	if flags.has("json") {
		return 0, emitJSON(stdout, report)
	}
	fmt.Fprint(stdout, RenderValidationText(report))
	return boolExitCode(report.OK), nil
}

func cmdReport(args []string, stdout io.Writer) (int, error) {
	flags := parseFlags(args)
	dataset, err := loadDataset(flags)
	if err != nil {
		return 1, err
	}
	report := BuildReport(dataset, currentTime())
	out := flags.get("out", "")
	if out == "" {
		return 0, emitJSON(stdout, report)
	}
	if err := WriteJSONFile(out, report); err != nil {
		return 1, err
	}
	fmt.Fprint(stdout, RenderReportText(report))
	fmt.Fprintf(stdout, "\n决策链报告已写入 %s\n", out)
	return 0, nil
}

func cmdMock(args []string, stdout io.Writer) (int, error) {
	flags := parseFlags(args)
	if len(flags.positional) == 0 || flags.positional[0] != "overlap" {
		return 2, fmt.Errorf("mock 仅支持 `mock overlap`，用于本地确定性重叠发言演练")
	}
	dataset, err := loadDataset(flags)
	if err != nil {
		return 1, err
	}
	drill := RunOverlapDrill(dataset, currentTime())
	out := flags.get("out", "")
	if out == "" {
		return 0, emitJSON(stdout, drill)
	}
	if err := WriteJSONFile(out, drill); err != nil {
		return 1, err
	}
	fmt.Fprint(stdout, RenderMockText(drill))
	fmt.Fprintf(stdout, "\nMock 演练 JSON 已写入 %s\n", out)
	return boolExitCode(drill.Summary.FailedAssertions == 0), nil
}

func cmdMinutes(args []string, stdout io.Writer) (int, error) {
	flags := parseFlags(args)
	dataset, err := loadDataset(flags)
	if err != nil {
		return 1, err
	}
	report := BuildReport(dataset, currentTime())
	markdown := RenderMinutesMarkdown(dataset, report)
	out := flags.get("out", "")
	if out == "" {
		_, err := io.WriteString(stdout, markdown)
		return 0, err
	}
	if dir := filepath.Dir(out); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return 1, err
		}
	}
	if err := os.WriteFile(out, []byte(markdown), 0o644); err != nil {
		return 1, err
	}
	fmt.Fprintf(stdout, "依赖链会议纪要已写入 %s\n", out)
	return 0, nil
}

func boolExitCode(ok bool) int {
	if ok {
		return 0
	}
	return 1
}
