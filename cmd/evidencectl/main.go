package main

import (
	"fmt"
	"os"

	"evidencepack/internal/evidencepack"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "demo":
		err = demo(os.Args[2:])
	case "build":
		err = buildCmd(os.Args[2:])
	case "export":
		err = exportCmd(os.Args[2:])
	case "supplement":
		err = supplementCmd(os.Args[2:])
	case "grant":
		err = grantCmd(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		err = fmt.Errorf("未知子命令: %s", os.Args[1])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `evidencectl — 分析结论证据包工具（仅使用 Go 1.24 标准库）

用法:
  evidencectl demo       [-store DIR]
  evidencectl build      -store DIR -version V [-missing query,chart,sample,model_version]
  evidencectl export     -store DIR -package PKG_ID -include query,chart[,sample,model_version]
  evidencectl supplement -store DIR -package PKG_ID -kind K -id ID -title T -file PATH
  evidencectl grant      -store DIR -package PKG_ID -grantee EMAIL -role viewer|auditor [-hours N]
`)
}

func parseKindList(raw string) ([]evidencepack.Kind, error) {
	if raw == "" {
		return nil, nil
	}
	var kinds []evidencepack.Kind
	for _, token := range splitCSV(raw) {
		k := evidencepack.Kind(token)
		if !k.Valid() {
			return nil, fmt.Errorf("未知证据类型 %q", token)
		}
		kinds = append(kinds, k)
	}
	return kinds, nil
}

func splitCSV(raw string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(raw); i++ {
		if i == len(raw) || raw[i] == ',' {
			token := raw[start:i]
			if token != "" {
				out = append(out, token)
			}
			start = i + 1
		}
	}
	return out
}

func openStore(dir string) (*evidencepack.Store, error) {
	if dir == "" {
		return nil, fmt.Errorf("缺少 -store 参数")
	}
	return evidencepack.OpenStore(dir)
}
