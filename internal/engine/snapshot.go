package engine

import (
	"crypto/sha256"
	"encoding/hex"

	"snapstudy/internal/domain"
)

// FreezeSnapshot copies every non-withdrawn slice into an immutable
// snapshot and pins content hashes for reproducibility checks.
func (e *Engine) FreezeSnapshot() (*domain.Snapshot, error) {
	slices, err := e.st.ListSlices()
	if err != nil {
		return nil, err
	}
	id, err := e.st.NextID("snapshot")
	if err != nil {
		return nil, err
	}
	snap := &domain.Snapshot{
		ID:         id,
		TakenAt:    e.now().UTC(),
		Slices:     map[string]domain.FrozenSliceRef{},
		SliceOrder: []string{},
	}
	frozen := map[string][]byte{}
	superseded := map[string]bool{}
	for _, sl := range slices {
		if sl.Supersedes != "" {
			superseded[sl.Supersedes] = true
		}
	}
	for _, sl := range slices {
		if sl.Withdrawn || superseded[sl.ID] {
			continue
		}
		b, err := marshalSlice(sl)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		hash := hex.EncodeToString(sum[:])
		frozen[sl.ID] = b
		snap.Slices[sl.ID] = domain.FrozenSliceRef{
			SliceID:       sl.ID,
			Version:       sl.Version,
			Withdrawn:     sl.Withdrawn,
			ContentSHA256: hash,
			Path:          "slices/" + sl.ID + ".json",
		}
		snap.SliceOrder = append(snap.SliceOrder, sl.ID)
	}
	if _, err := e.st.SaveSnapshot(snap, frozen); err != nil {
		return nil, err
	}
	return snap, nil
}

// VerifySnapshot recomputes hashes of frozen slice files and reports
// any drift or missing file. A clean verification means every claim
// bound to this snapshot can still be reproduced byte-for-byte.
func (e *Engine) VerifySnapshot(snapshotID string) ([]string, error) {
	snap, err := e.st.LoadSnapshot(snapshotID)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, sliceID := range snap.SliceOrder {
		ref := snap.Slices[sliceID]
		sl, err := e.st.LoadFrozenSlice(snapshotID, sliceID)
		if err != nil {
			problems = append(problems, "missing frozen slice "+sliceID+": "+err.Error())
			continue
		}
		b, err := marshalSlice(sl)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != ref.ContentSHA256 {
			problems = append(problems, "hash drift on "+sliceID)
		}
		if sl.Version != ref.Version {
			problems = append(problems, "version drift on "+sliceID)
		}
	}
	return problems, nil
}
