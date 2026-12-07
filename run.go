package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// RollbackSteps is the human/operator runbook embedded in every basis file.
// The <runId> token is a literal placeholder resolved by the operator or by
// the rollback command's --run selection.
var RollbackSteps = []string{
	"校验 rollback/<runId>/before_records.json 的 SHA-256 与本依据一致",
	"将 before_records.json 原样恢复到 state/current_records.json",
	"停止消费 state/migrated_records.json 的自动子集结果，或按 inverseMappings 反向改回字段名",
	"为回滚动作追加新的 run evidence，不覆盖本轮证据",
}

// RunDemo executes one full guarded migration round and persists every
// artifact plus the immutable run evidence.
func RunDemo(root string) (*RunEvidence, *RollbackBasis, error) {
	started := time.Now().UTC()
	store, err := NewStore(root)
	if err != nil {
		return nil, nil, err
	}
	scenario := BuiltinScenario()
	runID := NewRunID("demo", started)
	plan := BuildPlan(&scenario)

	canonical, err := json.Marshal(scenario)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal canonical scenario: %w", err)
	}
	inputRef := FileRef{
		Role:   "canonical-scenario",
		Path:   "memory://builtin-deterministic-mock",
		SHA256: SHA256Bytes(canonical),
		Bytes:  len(canonical),
		Source: mockSource,
	}

	mappingPath := store.Path("schema_mapping.json")
	currentPath := store.Path("state", "current_records.json")
	migratedPath := store.Path("state", "migrated_records.json")
	runDir := store.Path("rollback", runID)
	snapshotPath := filepath.Join(runDir, "before_records.json")
	basisRunPath := filepath.Join(runDir, "rollback_basis.json")
	basisLatestPath := store.Path("rollback_basis.json")
	evidencePath := store.Path("runs", runID+".json")

	currentBytes, err := WriteJSON(currentPath, scenario.Records)
	if err != nil {
		return nil, nil, err
	}
	if err := WriteBytes(snapshotPath, currentBytes); err != nil {
		return nil, nil, err
	}

	migrated, err := ApplyAutomaticSubset(&scenario, plan, runID, time.Now().UTC())
	if err != nil {
		return nil, nil, err
	}
	migratedBytes, err := WriteJSON(migratedPath, migrated)
	if err != nil {
		return nil, nil, err
	}

	mappingFile := MappingFile{
		Kind:           KindMapping,
		RunID:          runID,
		GeneratedAt:    time.Now().UTC(),
		ScenarioSource: scenario.Source,
		Inputs:         []FileRef{inputRef},
		Plan:           plan,
	}
	mappingBytes, err := WriteJSON(mappingPath, mappingFile)
	if err != nil {
		return nil, nil, err
	}

	appliedIDs := make([]string, 0, len(plan.AutoMigratable))
	for _, m := range plan.AutoMigratable {
		appliedIDs = append(appliedIDs, m.MappingID)
	}
	inverses := []InverseMapping{}
	for _, ch := range scenario.Changes {
		if ch.Inverse != nil {
			inverses = append(inverses, *ch.Inverse)
		}
	}

	basis := &RollbackBasis{
		Kind:                  KindBasis,
		RunID:                 runID,
		CreatedAt:             time.Now().UTC(),
		Command:               "demo",
		MappingPath:           mappingPath,
		MappingSHA256:         SHA256Bytes(mappingBytes),
		OriginalRecordsPath:   currentPath,
		OriginalRecordsSHA256: SHA256Bytes(currentBytes),
		OriginalRecordCount:   len(scenario.Records.Rows),
		BeforeSnapshotPath:    snapshotPath,
		BeforeSnapshotSHA256:  SHA256Bytes(currentBytes),
		MigratedRecordsPath:   migratedPath,
		MigratedSHA256:        SHA256Bytes(migratedBytes),
		CurrentRecordsPath:    currentPath,
		AppliedMappingIDs:     appliedIDs,
		InverseMappings:       inverses,
		RollbackSteps:         RollbackSteps,
		Status:                "available",
	}
	basisBytes, err := WriteJSON(basisRunPath, basis)
	if err != nil {
		return nil, nil, err
	}
	if err := WriteBytes(basisLatestPath, basisBytes); err != nil {
		return nil, nil, err
	}

	outputs := []FileRef{
		{Role: "structural-mapping", Path: mappingPath, SHA256: SHA256Bytes(mappingBytes), Bytes: len(mappingBytes)},
		{Role: "current-records", Path: currentPath, SHA256: SHA256Bytes(currentBytes), Bytes: len(currentBytes)},
		{Role: "before-rollback-snapshot", Path: snapshotPath, SHA256: SHA256Bytes(currentBytes), Bytes: len(currentBytes)},
		{Role: "automatic-migration-output", Path: migratedPath, SHA256: SHA256Bytes(migratedBytes), Bytes: len(migratedBytes)},
		{Role: "run-rollback-basis", Path: basisRunPath, SHA256: SHA256Bytes(basisBytes), Bytes: len(basisBytes)},
		{Role: "latest-rollback-basis", Path: basisLatestPath, SHA256: SHA256Bytes(basisBytes), Bytes: len(basisBytes)},
	}

	evidence := &RunEvidence{
		Kind:                KindEvidence,
		RunID:               runID,
		Command:             "demo",
		StartedAt:           started,
		FinishedAt:          time.Now().UTC(),
		GoVersion:           runtime.Version(),
		GoDirective:         GoDirective,
		StandardLibraryOnly: true,
		ArtifactRoot:        store.Root,
		ScenarioSource:      scenario.Source,
		Inputs:              []FileRef{inputRef},
		Outputs:             outputs,
		Plan:                plan,
		Rollback:            *basis,
		Message:             plan.Summary.RiskMessage,
	}
	evidenceBytes, err := WriteJSON(evidencePath, evidence)
	if err != nil {
		return nil, nil, err
	}
	if err := AppendIndex(store.Root, IndexEntry{
		RunID:     runID,
		Kind:      "demo",
		File:      runID + ".json",
		SHA256:    SHA256Bytes(evidenceBytes),
		WrittenAt: time.Now().UTC(),
	}); err != nil {
		return nil, nil, err
	}
	return evidence, basis, nil
}

// RunRollback verifies the basis snapshot hash and restores the original
// records, then appends a new rollback run evidence without touching the
// original demo evidence.
func RunRollback(root, demoRunID string) (*RunEvidence, error) {
	started := time.Now().UTC()
	store, err := NewStore(root)
	if err != nil {
		return nil, err
	}

	basisPath := store.Path("rollback_basis.json")
	if demoRunID != "" {
		basisPath = store.Path("rollback", demoRunID, "rollback_basis.json")
	}
	basisBytes, err := os.ReadFile(basisPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("rollback basis not found at %q; run `schemaguard demo` first", basisPath)
		}
		return nil, fmt.Errorf("read rollback basis %q: %w", basisPath, err)
	}
	var basis RollbackBasis
	if err := json.Unmarshal(basisBytes, &basis); err != nil {
		return nil, fmt.Errorf("parse rollback basis %q: %w", basisPath, err)
	}

	snapshotBytes, err := os.ReadFile(basis.BeforeSnapshotPath)
	if err != nil {
		return nil, fmt.Errorf("read before snapshot %q: %w", basis.BeforeSnapshotPath, err)
	}
	if got := SHA256Bytes(snapshotBytes); got != basis.BeforeSnapshotSHA256 {
		return nil, fmt.Errorf("snapshot hash mismatch: expected %s, got %s", basis.BeforeSnapshotSHA256, got)
	}
	if got := SHA256Bytes(snapshotBytes); got != basis.OriginalRecordsSHA256 {
		return nil, fmt.Errorf("snapshot does not match original records hash: expected %s, got %s", basis.OriginalRecordsSHA256, got)
	}

	restoredPath := store.Path("state", "restored_records.json")
	if err := WriteBytes(basis.CurrentRecordsPath, snapshotBytes); err != nil {
		return nil, err
	}
	if err := WriteBytes(restoredPath, snapshotBytes); err != nil {
		return nil, err
	}

	rollbackRunID := NewRunID("rollback", time.Now().UTC())
	outputs := []FileRef{
		{Role: "restored-current-records", Path: basis.CurrentRecordsPath, SHA256: SHA256Bytes(snapshotBytes), Bytes: len(snapshotBytes)},
		{Role: "restored-snapshot-copy", Path: restoredPath, SHA256: SHA256Bytes(snapshotBytes), Bytes: len(snapshotBytes)},
		{Role: "rollback-basis", Path: basisPath, SHA256: SHA256Bytes(basisBytes)},
	}
	evidence := &RunEvidence{
		Kind:                KindEvidence,
		RunID:               rollbackRunID,
		Command:             "rollback",
		StartedAt:           started,
		FinishedAt:          time.Now().UTC(),
		GoVersion:           runtime.Version(),
		GoDirective:         GoDirective,
		StandardLibraryOnly: true,
		ArtifactRoot:        store.Root,
		ScenarioSource:      "rollback-of-" + basis.RunID,
		Inputs:              nil,
		Outputs:             outputs,
		Plan:                Plan{},
		Rollback:            basis,
		Message:             fmt.Sprintf("已按 %s 恢复 %d 条旧记录；快照哈希校验通过", basis.RunID, basis.OriginalRecordCount),
	}
	evidenceBytes, err := WriteJSON(store.Path("runs", rollbackRunID+".json"), evidence)
	if err != nil {
		return nil, err
	}
	if err := AppendIndex(store.Root, IndexEntry{
		RunID:     rollbackRunID,
		Kind:      "rollback",
		File:      rollbackRunID + ".json",
		SHA256:    SHA256Bytes(evidenceBytes),
		WrittenAt: time.Now().UTC(),
	}); err != nil {
		return nil, err
	}
	return evidence, nil
}

// RunVerify re-checks every index entry hash and the latest basis chain.
func RunVerify(root string) error {
	store, err := NewStore(root)
	if err != nil {
		return err
	}
	entries, err := ReadIndex(store.Root)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("no run evidence index found under %s", store.Path("runs", "index.jsonl"))
	}
	for _, entry := range entries {
		path := store.Path("runs", entry.File)
		hash, _, err := SHA256File(path)
		if err != nil {
			return fmt.Errorf("verify %s: %w", entry.File, err)
		}
		if hash != entry.SHA256 {
			return fmt.Errorf("index hash mismatch for %s: index=%s file=%s", entry.RunID, entry.SHA256, hash)
		}
	}
	basisBytes, err := os.ReadFile(store.Path("rollback_basis.json"))
	if err != nil {
		return fmt.Errorf("read latest rollback basis: %w", err)
	}
	var basis RollbackBasis
	if err := json.Unmarshal(basisBytes, &basis); err != nil {
		return err
	}
	if hash, _, err := SHA256File(basis.BeforeSnapshotPath); err == nil && hash != basis.BeforeSnapshotSHA256 {
		return fmt.Errorf("latest basis snapshot hash mismatch for %s", basis.RunID)
	}
	fmt.Printf("verify OK: %d indexed run evidence file(s), latest basis %s intact\n", len(entries), basis.RunID)
	return nil
}
