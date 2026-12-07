package cli

import (
	"fmt"
	"strings"
)

type flagSpec struct {
	value  bool
	repeat bool
}

type parsedArgs struct {
	Pos    []string
	Values map[string][]string
	Bools  map[string]bool
}

func (p parsedArgs) one(name string) string {
	if vs := p.Values[name]; len(vs) > 0 {
		return vs[len(vs)-1]
	}
	return ""
}

func (p parsedArgs) many(name string) []string {
	return p.Values[name]
}

func parseFlags(args []string, specs map[string]flagSpec) (parsedArgs, error) {
	out := parsedArgs{Values: map[string][]string{}, Bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			out.Pos = append(out.Pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			out.Pos = append(out.Pos, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		inline := ""
		if j := strings.IndexByte(name, '='); j >= 0 {
			inline = name[j+1:]
			name = name[:j]
		}
		if name == "h" || name == "help" {
			out.Bools["help"] = true
			continue
		}
		spec, ok := specs[name]
		if !ok {
			return out, fmt.Errorf("unknown flag --%s", name)
		}
		if !spec.value {
			if inline != "" {
				return out, fmt.Errorf("flag --%s does not take a value", name)
			}
			out.Bools[name] = true
			continue
		}
		value := inline
		if value == "" {
			if i+1 >= len(args) {
				return out, fmt.Errorf("flag --%s requires a value", name)
			}
			i++
			value = args[i]
		}
		if spec.repeat {
			out.Values[name] = append(out.Values[name], value)
		} else {
			out.Values[name] = []string{value}
		}
	}
	return out, nil
}
