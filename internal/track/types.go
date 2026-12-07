package track

import "time"

// RecordRef 持续指向原始记录：来源文件、原始行号、记录标识三元组。
type RecordRef struct {
	Source   string `json:"source"`
	Line     int    `json:"line"`
	RecordID string `json:"record_id"`
}

// Key 返回稳定唯一键，用于去重与索引。
func (r RecordRef) Key() string {
	return r.Source + "#L" + itoa(r.Line) + "#" + r.RecordID
}

// ParentRecord 父表记录（一对多中的“一”）。
type ParentRecord struct {
	Ref    RecordRef `json:"ref"`
	Amount int64     `json:"amount"`
}

// ChildRecord 子表记录（一对多中的“多”）。
type ChildRecord struct {
	Ref      RecordRef `json:"ref"`
	ParentID string    `json:"parent_id"`
	Qty      int64     `json:"qty"`
}

// ExpectedLink 声明一对多关系中应当存在的子记录。
type ExpectedLink struct {
	ParentRef        RecordRef `json:"parent_ref"`
	ExpectedChildRef RecordRef `json:"expected_child_ref"`
}

// Dataset 本地 mock 数据集快照。
type Dataset struct {
	Name     string         `json:"name"`
	Parents  []ParentRecord `json:"parents"`
	Children []ChildRecord  `json:"children"`
	Expected []ExpectedLink `json:"expected_links"`
}

// SourceLine 逐行来源说明。
type SourceLine struct {
	Role       string    `json:"role"`
	Ref        RecordRef `json:"ref"`
	FieldsUsed []string  `json:"fields_used"`
}

// Lineage 行级血缘，与连接版本共同保存。
type Lineage struct {
	JoinVersion string       `json:"join_version"`
	Parent      RecordRef    `json:"parent_ref"`
	Child       RecordRef    `json:"child_ref"`
	Sources     []SourceLine `json:"sources"`
}

// JoinedRow 保留每一条原始父-子配对行，不以合并对象替代。
type JoinedRow struct {
	RowID        string  `json:"row_id"`
	JoinVersion  string  `json:"join_version"`
	ParentID     string  `json:"parent_id"`
	ChildID      string  `json:"child_id"`
	ParentAmount int64   `json:"parent_amount"`
	ChildQty     int64   `json:"child_qty"`
	Lineage      Lineage `json:"lineage"`
}

// MissingChild 描述缺失的子记录及其父行来源。
type MissingChild struct {
	ParentRef        RecordRef `json:"parent_ref"`
	ExpectedChildRef RecordRef `json:"expected_child_ref"`
	Reason           string    `json:"reason"`
}

// ResultSet 一次连接的完整结果，连接版本随行级血缘一起保存。
type ResultSet struct {
	Name        string         `json:"name"`
	JoinVersion string         `json:"join_version"`
	GeneratedAt time.Time      `json:"generated_at"`
	Complete    bool           `json:"complete"`
	Missing     []MissingChild `json:"missing_children,omitempty"`
	Rows        []JoinedRow    `json:"rows"`
}

// RowEvidence 摘要中每一行的来源证据，逐行说清数字从哪里来。
type RowEvidence struct {
	RowID                  string    `json:"row_id"`
	Parent                 RecordRef `json:"parent_ref"`
	Child                  RecordRef `json:"child_ref"`
	ParentAmountConsidered bool      `json:"parent_amount_considered"`
	ChildQtyConsidered     bool      `json:"child_qty_considered"`
}

// Summary 汇总结果；不完整时停止汇总，不产出任何总额。
type Summary struct {
	JoinVersion                   string        `json:"join_version"`
	Complete                      bool          `json:"complete"`
	Halted                        bool          `json:"halted,omitempty"`
	HaltReason                    string        `json:"halt_reason,omitempty"`
	DistinctParentCount           int           `json:"distinct_parent_count,omitempty"`
	JoinedRowCount                int           `json:"joined_row_count,omitempty"`
	ParentAmountTotal             int64         `json:"parent_amount_total,omitempty"`
	ChildQtyTotal                 int64         `json:"child_qty_total,omitempty"`
	InflatedParentAmountOnDupRows int64         `json:"inflated_parent_amount_if_summing_duplicate_rows,omitempty"`
	Evidence                      []RowEvidence `json:"evidence,omitempty"`
}

// Change 审计记录，人工修正与整批回退都必须留存旧值。
type Change struct {
	ChangeID      string    `json:"change_id"`
	BatchID       string    `json:"batch_id"`
	Kind          string    `json:"kind"`
	Reverses      string    `json:"reverses_change_id,omitempty"`
	Target        RecordRef `json:"target"`
	OriginalRowID string    `json:"original_row_id"`
	Field         string    `json:"field"`
	OldValue      *string   `json:"old_value"`
	NewValue      *string   `json:"new_value"`
	Reason        string    `json:"reason"`
	At            time.Time `json:"at"`
}

// TrackingFile 最终落盘的 JSON 追踪文件结构。
type TrackingFile struct {
	SchemaVersion   string    `json:"schema_version"`
	GeneratedAt     time.Time `json:"generated_at"`
	Toolchain       string    `json:"toolchain"`
	Mock            Dataset   `json:"mock_dataset"`
	InitialJoin     ResultSet `json:"initial_join"`
	InitialSummary  Summary   `json:"initial_summary"`
	CorrectionBatch string    `json:"correction_batch_id"`
	Corrections     []Change  `json:"corrections"`
	Rejoin          ResultSet `json:"rejoin_after_correction"`
	RejoinSummary   Summary   `json:"rejoin_summary"`
	RollbackBatch   string    `json:"rollback_batch_id"`
	Rollbacks       []Change  `json:"rollbacks"`
	FinalJoin       ResultSet `json:"final_join_after_rollback"`
	FinalSummary    Summary   `json:"final_summary"`
	AuditTrail      []Change  `json:"audit_trail"`
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
