package main

// TaskSpec is a downstream task pinned to a schema version.
type TaskSpec struct {
	ID            string `json:"taskId"`
	Name          string `json:"taskName"`
	Status        string `json:"status"`
	PinnedVersion string `json:"pinnedVersion"`
}

// DepSpec is one downstream task dependency attached to a structural change.
// Slice order is the canonical evidence order for affectedTasks.
type DepSpec struct {
	TaskID    string `json:"taskId"`
	Reference string `json:"reference"`
	Usage     string `json:"usage"`
}

// ChangeSpec is one upstream structural change between the two schema versions.
type ChangeSpec struct {
	ID          string          `json:"mappingId"`
	LogicalKey  string          `json:"logicalKey"`
	ChangeKind  string          `json:"changeKind"`
	MappingMode string          `json:"mappingMode"`
	Transform   string          `json:"transform"`
	Old         *FieldSpec      `json:"oldField,omitempty"`
	New         *FieldSpec      `json:"newField,omitempty"`
	ValueField  string          `json:"valueField,omitempty"`
	Inverse     *InverseMapping `json:"inverse,omitempty"`
	Deps        []DepSpec       `json:"deps,omitempty"`
}

// Scenario is the canonical builtin deterministic mock scenario.
type Scenario struct {
	SchemaID   string       `json:"schemaId"`
	OldVersion string       `json:"oldVersion"`
	NewVersion string       `json:"newVersion"`
	Source     string       `json:"source"`
	Tasks      []TaskSpec   `json:"tasks"`
	Changes    []ChangeSpec `json:"changes"`
	Records    RecordSet    `json:"records"`
}

const mockSource = "builtin-deterministic-mock"

// BuiltinScenario returns the fixed local mock that injects mixed JSON types
// (number / string / bool / null / object / array) across eight records.
func BuiltinScenario() Scenario {
	return Scenario{
		SchemaID:   "commerce.orders",
		OldVersion: "orders-v1",
		NewVersion: "orders-v2",
		Source:     mockSource,
		Tasks:      builtinTasks(),
		Changes:    builtinChanges(),
		Records:    builtinRecords(),
	}
}

// ChangeByID indexes the change specs of a scenario.
func (s Scenario) ChangeByID(id string) *ChangeSpec {
	for i := range s.Changes {
		if s.Changes[i].ID == id {
			return &s.Changes[i]
		}
	}
	return nil
}

func builtinTasks() []TaskSpec {
	return []TaskSpec{
		{ID: "task-order-stream", Name: "订单流实时增强", Status: "running", PinnedVersion: "orders-v1"},
		{ID: "task-order-archive", Name: "历史订单归档", Status: "running", PinnedVersion: "orders-v1"},
		{ID: "task-risk-signal", Name: "风险信号提取", Status: "running", PinnedVersion: "orders-v1"},
		{ID: "task-invoice-queue", Name: "发票批量生成", Status: "queued", PinnedVersion: "orders-v1"},
		{ID: "task-legacy-report", Name: "2026 旧版经营报表", Status: "succeeded", PinnedVersion: "orders-v1"},
		{ID: "task-current-dashboard", Name: "新版订单看板", Status: "running", PinnedVersion: "orders-v2"},
	}
}
