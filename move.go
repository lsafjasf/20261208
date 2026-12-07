package planreview

import "fmt"

// InvalidatedDimension names a dimension reference that no longer
// matches its block's revision.
type InvalidatedDimension struct {
	ID               string `json:"id"`
	BlockID          string `json:"block_id"`
	PreviousRevision int    `json:"previous_revision"`
	CurrentRevision  int    `json:"current_revision"`
	Reason           string `json:"reason"`
}

// MoveResult reports the old/new block bounds and every stale dimension.
type MoveResult struct {
	BlockID     string                 `json:"block_id"`
	OldBounds   Rect                   `json:"old_bounds"`
	NewBounds   Rect                   `json:"new_bounds"`
	Revision    int                    `json:"revision"`
	Invalidated []InvalidatedDimension `json:"invalidated_dimensions"`
}

// MoveBlock repositions a block and marks every dimension attached to
// its previous revision stale. The dimensions remain in the document for
// audit instead of being deleted or silently re-anchored.
func MoveBlock(d *Drawing, blockID string, dx, dy float64) (MoveResult, error) {
	for i := range d.Blocks {
		if d.Blocks[i].ID != blockID {
			continue
		}
		block := &d.Blocks[i]
		oldBounds := block.Bounds()
		oldRevision := block.Revision
		block.Insert.X += dx
		block.Insert.Y += dy
		block.Revision++
		result := MoveResult{
			BlockID:   block.ID,
			OldBounds: oldBounds,
			NewBounds: block.Bounds(),
			Revision:  block.Revision,
		}
		reason := fmt.Sprintf("block %s moved after dimension was attached (revision %d -> %d)",
			block.ID, oldRevision, block.Revision)
		for j := range d.Dimensions {
			dim := &d.Dimensions[j]
			if dim.BlockID != blockID {
				continue
			}
			if dim.BlockRevision != block.Revision {
				previous := dim.BlockRevision
				dim.Valid = false
				dim.StaleReason = reason
				result.Invalidated = append(result.Invalidated, InvalidatedDimension{
					ID:               dim.ID,
					BlockID:          block.ID,
					PreviousRevision: previous,
					CurrentRevision:  block.Revision,
					Reason:           reason,
				})
			}
		}
		return result, nil
	}
	return MoveResult{}, fmt.Errorf("block %s not found", blockID)
}

// DimensionAudit independently rechecks each dimension against the
// current block revision, so stale flags survive a JSON round trip.
type DimensionAudit struct {
	ID            string  `json:"id"`
	BlockID       string  `json:"block_id"`
	BlockRevision int     `json:"block_revision"`
	Current       int     `json:"current_block_revision"`
	ValueMM       float64 `json:"value_mm"`
	Valid         bool    `json:"valid"`
	Reason        string  `json:"reason,omitempty"`
}

func AuditDimensions(d Drawing) []DimensionAudit {
	out := make([]DimensionAudit, 0, len(d.Dimensions))
	for _, dim := range d.Dimensions {
		audit := DimensionAudit{
			ID:            dim.ID,
			BlockID:       dim.BlockID,
			BlockRevision: dim.BlockRevision,
			ValueMM:       dim.ValueMM,
		}
		block, ok := d.BlockByID(dim.BlockID)
		if !ok {
			audit.Reason = "referenced block no longer exists"
			out = append(out, audit)
			continue
		}
		audit.Current = block.Revision
		if dim.BlockRevision != block.Revision {
			audit.Reason = fmt.Sprintf("dimension was attached at block revision %d; block is now revision %d",
				dim.BlockRevision, block.Revision)
			out = append(out, audit)
			continue
		}
		if !dim.Valid && dim.StaleReason != "" {
			audit.Reason = dim.StaleReason
			out = append(out, audit)
			continue
		}
		audit.Valid = true
		out = append(out, audit)
	}
	return out
}
