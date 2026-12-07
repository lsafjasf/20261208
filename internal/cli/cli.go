package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"summaryrank/internal/model"
	"summaryrank/internal/rank"
	"summaryrank/internal/store"
	"summaryrank/internal/summary"
	"summaryrank/internal/weights"
)

const (
	weightsPath  = "config/weights.json"
	locksPath    = "config/paragraph_locks.json"
	artifactsDir = "artifacts"
	stateSubdir  = "state"
)

// Config 汇总一次运行需要的根目录与时间。
type Config struct {
	Root   string
	OutDir string
	Now    string
}

func (c Config) stateDir() string {
	return filepath.Join(c.OutDir, stateSubdir)
}

func (c Config) statePath() string {
	return filepath.Join(c.stateDir(), "state.json")
}

func loadProfile(c Config) (model.WeightProfile, error) {
	var p model.WeightProfile
	if err := store.LoadJSON(filepath.Join(c.Root, weightsPath), &p); err != nil {
		return p, err
	}
	if err := weights.Replay(p); err != nil {
		return p, fmt.Errorf("weight profile replay failed: %w", err)
	}
	return p, nil
}

func loadLocks(c Config) ([]model.Lock, error) {
	var lf model.LockFile
	if err := store.LoadJSON(filepath.Join(c.Root, locksPath), &lf); err != nil {
		return nil, err
	}
	return lf.Locks, nil
}

func loadMetrics(c Config, rel string) ([]model.Metric, error) {
	var mf model.MetricFile
	if err := store.LoadJSON(filepath.Join(c.Root, rel), &mf); err != nil {
		return nil, err
	}
	return mf.Metrics, nil
}

func loadParagraphs(c Config, rel string) ([]model.Paragraph, error) {
	var pf model.ParagraphFile
	if err := store.LoadJSON(filepath.Join(c.Root, rel), &pf); err != nil {
		return nil, err
	}
	return pf.Paragraphs, nil
}

func sourceHashes(c Config, rels []string) (map[string]string, error) {
	out := map[string]string{}
	for _, rel := range rels {
		b, err := os.ReadFile(filepath.Join(c.Root, rel))
		if err != nil {
			return nil, err
		}
		out[rel] = store.HashBytes(b)
	}
	return out, nil
}

func buildSummary(snap model.Snapshot, generatedAt string) summary.Summary {
	r := rank.Run(snap.WeightProfile.ProfileID,
		snap.WeightProfile.Weights, snap.WeightProfile.Scales, snap.Metrics)
	return summary.Build(snap, r, generatedAt, nil)
}

// Run 分发子命令。
func Run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: summaryrank <rehearse|freeze|receive|backfill|rollback|render> [flags]")
	}
	c := Config{Root: ".", Now: ""}
	cmd := args[0]
	rest := args[1:]

	root, outDir, now, rest2, err := parseGlobal(rest)
	if err != nil {
		return err
	}
	c.Root, c.OutDir, c.Now = root, outDir, now

	switch cmd {
	case "rehearse":
		return cmdRehearse(c, rest2)
	case "freeze":
		return cmdFreeze(c, rest2)
	case "receive":
		return cmdReceive(c, rest2)
	case "backfill":
		return cmdBackfill(c, rest2)
	case "rollback":
		return cmdRollback(c, rest2)
	case "render":
		return cmdRender(c, rest2)
	default:
		return fmt.Errorf("unknown subcommand %q", cmd)
	}
}

func parseGlobal(args []string) (root, outDir, now string, rest []string, err error) {
	root = "."
	outDir = artifactsDir
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--root":
			i++
			if i >= len(args) {
				return "", "", "", nil, fmt.Errorf("--root needs a value")
			}
			root = args[i]
		case "--at":
			i++
			if i >= len(args) {
				return "", "", "", nil, fmt.Errorf("--at needs a value")
			}
			now = args[i]
		case "--artifacts":
			i++
			if i >= len(args) {
				return "", "", "", nil, fmt.Errorf("--artifacts needs a value")
			}
			outDir = args[i]
		default:
			rest = append(rest, args[i])
		}
	}
	if now == "" {
		now = "2026-12-08T02:15:32+08:00"
	}
	return root, outDir, now, rest, nil
}

func flagValue(args []string, name string) (string, bool) {
	for i := 0; i < len(args); i++ {
		if args[i] == name && i+1 < len(args) {
			return args[i+1], true
		}
	}
	return "", false
}

// absOrJoin 在 p 为绝对路径时直接返回，否则拼到 Root 下。
func absOrJoin(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}
