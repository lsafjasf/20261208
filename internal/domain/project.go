package domain

import "time"

// Project 是聚类工程的完整状态，整体原子写入一个 JSON 文件。
// 问题（Questions）是事实层，任何重跑都只重建簇而不改动问题坐标。
type Project struct {
	SchemaVersion int               `json:"schemaVersion"`
	ID            string            `json:"id"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
	Threshold     Threshold         `json:"threshold"`
	Questions     []Question        `json:"questions"`
	Clusters      []Cluster         `json:"clusters"`
	Archived      []ArchivedCluster `json:"archivedClusters,omitempty"`
	// ManualNames 以确定性签名为键保存人工命名，
	// 重跑产生相同签名时自动挂回，人工命名不会随重跑消失。
	ManualNames map[string]ManualName `json:"manualNames,omitempty"`
	Links       []QuestionLink        `json:"crossCourseLinks,omitempty"`
	Operations  []Operation           `json:"operations,omitempty"`
	Events      []Event               `json:"events,omitempty"`
	Runs        []ClusteringRun       `json:"runs,omitempty"`
}

type Threshold struct {
	Similarity float64   `json:"similarity"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Source     string    `json:"source"`
}

type ManualName struct {
	Name      string    `json:"name"`
	ClusterID string    `json:"clusterId"`
	NamedAt   time.Time `json:"namedAt"`
}

type ClusteringRun struct {
	At        time.Time `json:"at"`
	Threshold float64   `json:"threshold"`
	Trigger   string    `json:"trigger"`
	Clusters  int       `json:"clusters"`
	Notes     string    `json:"notes,omitempty"`
}

// QuestionByID 建索引，找不到返回 ok=false。
func (p *Project) QuestionByID(id string) (Question, bool) {
	for _, question := range p.Questions {
		if question.ID == id {
			return question, true
		}
	}
	return Question{}, false
}

// ClusterByID 在当前有效簇中查找。
func (p *Project) ClusterByID(id string) (int, bool) {
	for index := range p.Clusters {
		if p.Clusters[index].ID == id {
			return index, true
		}
	}
	return -1, false
}

// AddEvent 追加一条审计事件。
func (p *Project) AddEvent(level, message string, at time.Time) {
	p.Events = append(p.Events, Event{At: at, Level: level, Message: message})
}
