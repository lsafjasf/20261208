package track

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const SchemaVersion = "v1"

// RunPipeline 执行完整演示流水线并返回可落盘的追踪结果。
func RunPipeline(ds Dataset, clock func() TimeSource) (TrackingFile, error) {
	t0 := clock().Now()

	v1 := "join-v1-" + clock().Stamp()
	initialJoin := Join(ds, v1, t0)
	initialSummary := Summarize(initialJoin)

	store := NewChildStore(ds.Children)
	audit := NewAuditService(store)

	correctionBatch := "manual-correction"
	missingRef := initialJoin.Missing[0].ExpectedChildRef
	t1 := clock().Now()
	insertChange, err := audit.InsertChild(
		correctionBatch,
		ChildRecord{
			Ref:      missingRef,
			ParentID: initialJoin.Missing[0].ParentRef.RecordID,
			Qty:      7,
		},
		"manual correction: restore missing child row with original row id",
		t1,
	)
	if err != nil {
		return TrackingFile{}, err
	}

	correctedDS := Dataset{
		Name:     ds.Name,
		Parents:  ds.Parents,
		Children: store.List(),
		Expected: ds.Expected,
	}

	v2 := "join-v2-" + clock().Stamp()
	rejoin := Join(correctedDS, v2, clock().Now())
	rejoinSummary := Summarize(rejoin)

	rollbackBatch := "rollback-" + correctionBatch
	rollbacks, err := audit.RollbackBatch(
		correctionBatch,
		rollbackBatch,
		"batch rollback: restore pre-correction state, old values retained",
		clock().Now(),
	)
	if err != nil {
		return TrackingFile{}, err
	}

	rolledBackDS := Dataset{
		Name:     ds.Name,
		Parents:  ds.Parents,
		Children: store.List(),
		Expected: ds.Expected,
	}

	v3 := "join-v3-" + clock().Stamp()
	finalJoin := Join(rolledBackDS, v3, clock().Now())
	finalSummary := Summarize(finalJoin)

	return TrackingFile{
		SchemaVersion:   SchemaVersion,
		GeneratedAt:     clock().Now().UTC(),
		Toolchain:       "go1.24-stdlib",
		Mock:            ds,
		InitialJoin:     initialJoin,
		InitialSummary:  initialSummary,
		CorrectionBatch: correctionBatch,
		Corrections:     []Change{insertChange},
		Rejoin:          rejoin,
		RejoinSummary:   rejoinSummary,
		RollbackBatch:   rollbackBatch,
		Rollbacks:       rollbacks,
		FinalJoin:       finalJoin,
		FinalSummary:    finalSummary,
		AuditTrail:      audit.History(),
	}, nil
}

// WriteJSON 以缩进 JSON 保存追踪结果，所有引用继续指向原始记录。
func WriteJSON(path string, result TrackingFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
