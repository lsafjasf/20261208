// Package coverchain 用稳定标识把需求、设计、任务、测试四个阶段串成可追溯链路，
// 并在需求撤回、链接失效、链接冲突与人工豁免场景下给出不失真的覆盖结论。
// 仅使用 Go 1.24 标准库。
package coverchain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const Schema = "coverchain/v1"

// DefaultGeneratedAt 是报告里使用的固定场景时钟，保证同一份 mock 数据的输出可复现。
const DefaultGeneratedAt = "2026-12-08T02:00:00Z"

// Stage 表示稳定标识所处的阶段，顺序即正向追溯顺序。
type Stage string

const (
	StageRequirement Stage = "requirement"
	StageDesign      Stage = "design"
	StageTask        Stage = "task"
	StageTest        Stage = "test"
)

var stageRank = map[Stage]int{
	StageRequirement: 0,
	StageDesign:      1,
	StageTask:        2,
	StageTest:        3,
}

// DoneStatuses 是下游项“原始完成”的状态集合；撤回后这些完成只能算陈旧完成。
var DoneStatuses = map[string]bool{
	"completed": true,
	"passed":    true,
	"done":      true,
}

// Item 是任意阶段的一个稳定标识项。
type Item struct {
	ID       string `json:"id"`
	Stage    Stage  `json:"stage"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Root     bool   `json:"root,omitempty"`
	ParentID string `json:"parentId,omitempty"`
}

// Link 是两个稳定标识之间的一条带关系的链接。
type Link struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	To       string `json:"to"`
	Relation string `json:"relation"`
}

// Withdrawal 是一条需求撤回记录。
type Withdrawal struct {
	ID        string `json:"id"`
	TargetID  string `json:"targetId"`
	Reason    string `json:"reason"`
	Actor     string `json:"actor"`
	CreatedAt string `json:"createdAt"`
	Source    string `json:"source"`
}

// Exemption 是一条人工豁免申请；剩余覆盖依据必须写明。
type Exemption struct {
	ID                     string   `json:"id"`
	TargetID               string   `json:"targetId"`
	Kind                   string   `json:"kind"`
	Approver               string   `json:"approver"`
	Reason                 string   `json:"reason"`
	RemainingCoverageBasis string   `json:"remainingCoverageBasis"`
	EvidenceIDs            []string `json:"evidenceIds"`
	CreatedAt              string   `json:"createdAt"`
}

// Project 是本地 mock 工程的全部输入。
type Project struct {
	DataDir     string       `json:"-"`
	Items       []Item       `json:"items"`
	Links       []Link       `json:"links"`
	Withdrawals []Withdrawal `json:"withdrawals"`
	Exemptions  []Exemption  `json:"exemptions"`
}

type itemsFile struct {
	Items []Item `json:"items"`
}

type linksFile struct {
	Links []Link `json:"links"`
}

type withdrawalsFile struct {
	Withdrawals []Withdrawal `json:"withdrawals"`
}

type exemptionsFile struct {
	Exemptions []Exemption `json:"exemptions"`
}

// LoadProject 从 dataDir 读取 items/links/withdrawals/exemptions 四个 JSON 文件。
func LoadProject(dataDir string) (*Project, error) {
	project := &Project{DataDir: dataDir}

	var itemsDoc itemsFile
	if err := readJSONFile(filepath.Join(dataDir, "items.json"), &itemsDoc); err != nil {
		return nil, err
	}
	project.Items = itemsDoc.Items

	var linksDoc linksFile
	if err := readJSONFile(filepath.Join(dataDir, "links.json"), &linksDoc); err != nil {
		return nil, err
	}
	project.Links = linksDoc.Links

	var withdrawalsDoc withdrawalsFile
	if err := readJSONFile(filepath.Join(dataDir, "withdrawals.json"), &withdrawalsDoc); err != nil {
		return nil, err
	}
	project.Withdrawals = withdrawalsDoc.Withdrawals

	var exemptionsDoc exemptionsFile
	if err := readJSONFile(filepath.Join(dataDir, "exemptions.json"), &exemptionsDoc); err != nil {
		return nil, err
	}
	project.Exemptions = exemptionsDoc.Exemptions

	if err := validateProject(project); err != nil {
		return nil, err
	}
	return project, nil
}

func readJSONFile(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", path, err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	return nil
}

func validateProject(project *Project) error {
	seenItems := make(map[string]int, len(project.Items))
	for i := range project.Items {
		item := &project.Items[i]
		if item.ID == "" {
			return fmt.Errorf("items.json 第 %d 项缺少 id", i+1)
		}
		if _, ok := stageRank[item.Stage]; !ok {
			return fmt.Errorf("项 %s 的阶段非法: %q", item.ID, item.Stage)
		}
		if prev, dup := seenItems[item.ID]; dup {
			return fmt.Errorf("稳定标识重复: %s（第 %d 项与第 %d 项）", item.ID, prev+1, i+1)
		}
		seenItems[item.ID] = i
	}
	seenLinks := make(map[string]bool, len(project.Links))
	for _, link := range project.Links {
		if link.ID == "" {
			return fmt.Errorf("links.json 存在缺少 id 的链接")
		}
		if seenLinks[link.ID] {
			return fmt.Errorf("链接标识重复: %s", link.ID)
		}
		seenLinks[link.ID] = true
	}
	return nil
}
