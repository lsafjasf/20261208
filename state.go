package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Step 执行状态。
const (
	StatusPending  = "pending"
	StatusRunning  = "running"
	StatusDone     = "done"
	StatusFailed   = "failed"
	StatusReleased = "released"
)

// Resource 描述一步执行期间占用的资源。
type Resource struct {
	CPU int `json:"cpu"`
	Mem int `json:"memMB"`
}

// Step 是实验流程中的一个阶段。
type Step struct {
	ID         string            `json:"id"`
	Command    string            `json:"command"`
	Params     map[string]string `json:"params,omitempty"`
	Resources  Resource          `json:"resources"`
	Produces   []string          `json:"produces,omitempty"`
	Consumes   []string          `json:"consumes,omitempty"`
	DependsOn  []string          `json:"dependsOn,omitempty"`
	Checkpoint bool              `json:"checkpoint,omitempty"`
	Status     string            `json:"status"`
}

// ReleaseRecord 记录一次资源释放点。
type ReleaseRecord struct {
	At           string   `json:"at"`
	ReleasePoint string   `json:"releasePoint"`
	Reason       string   `json:"reason"`
	Steps        []string `json:"steps"`
	Released     Resource `json:"released"`
}

// OpRecord 记录最近一次操作的范围。
type OpRecord struct {
	Op    string   `json:"op"`
	At    string   `json:"at"`
	Scope []string `json:"scope"`
}

// Pipeline 是持久化到 JSON 的完整状态。
type Pipeline struct {
	Version     int               `json:"version"`
	Capacity    Resource          `json:"capacity"`
	Steps       []*Step           `json:"steps"`
	Releases    []ReleaseRecord   `json:"releases,omitempty"`
	Submissions map[string]string `json:"submissions,omitempty"`
	LastOp      *OpRecord         `json:"lastOp,omitempty"`
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func loadPipeline(path string) (*Pipeline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取状态文件: %w", err)
	}
	var p Pipeline
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("解析状态文件: %w", err)
	}
	if p.Submissions == nil {
		p.Submissions = map[string]string{}
	}
	return &p, nil
}

func savePipeline(path string, p *Pipeline) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Clean(path))
}

func (p *Pipeline) findStep(id string) (*Step, int) {
	for i, s := range p.Steps {
		if s.ID == id {
			return s, i
		}
	}
	return nil, -1
}

// recomputeDeps 根据 Consumes/Produces 重新推导全部依赖关系。
func (p *Pipeline) recomputeDeps() {
	for i, s := range p.Steps {
		var deps []string
		for _, art := range s.Consumes {
			for j := i - 1; j >= 0; j-- {
				if contains(p.Steps[j].Produces, art) {
					if !contains(deps, p.Steps[j].ID) {
						deps = append(deps, p.Steps[j].ID)
					}
					break
				}
			}
		}
		s.DependsOn = deps
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
