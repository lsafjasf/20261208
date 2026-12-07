package archive

import (
	"fmt"
	"sort"
	"strings"

	"archiveentity/internal/model"
)

type EvidenceInput struct {
	Basis     []string
	Citations []string
}

// Merge is always an explicit operator action. It creates a new entity node,
// keeps both parent nodes, and records every cited record/source.
func (s *Service) Merge(entityIDs []string, label, id string, ev EvidenceInput) (model.Entity, error) {
	var child model.Entity
	_, err := s.transact(false, "merge", strings.Join(entityIDs, ","), func(st *model.State, at string) (map[string]string, error) {
		if len(entityIDs) < 2 {
			return nil, fmt.Errorf("merge requires at least two entity ids")
		}
		var parents []model.Entity
		seen := map[string]bool{}
		for _, eid := range entityIDs {
			eid = strings.TrimSpace(eid)
			if seen[eid] {
				return nil, fmt.Errorf("entity %s was supplied twice", eid)
			}
			seen[eid] = true
			e, ok := st.EntityByID(eid)
			if !ok {
				return nil, fmt.Errorf("%w: entity %s", model.ErrNotFound, eid)
			}
			if e.Status != model.StatusActive {
				return nil, fmt.Errorf("%w: entity %s is %s, not active", ErrConflict, eid, e.Status)
			}
			if len(e.RecordIDs) == 0 {
				return nil, fmt.Errorf("%w: entity %s has no records", ErrConflict, eid)
			}
			parents = append(parents, e)
		}
		for i := 1; i < len(parents); i++ {
			if parents[i].Kind != parents[0].Kind {
				return nil, fmt.Errorf("%w: cannot merge %s and %s across kinds", ErrConflict, parents[0].Kind, parents[i].Kind)
			}
		}
		memberSeen := map[string]string{}
		var recordIDs []string
		for _, e := range parents {
			for _, rid := range e.RecordIDs {
				if other, ok := memberSeen[rid]; ok {
					return nil, fmt.Errorf("%w: record %s is already in active entities %s and %s", ErrConflict, rid, other, e.ID)
				}
				memberSeen[rid] = e.ID
				if _, ok := st.RecordByID(rid); !ok {
					return nil, fmt.Errorf("%w: entity %s references missing record %s", ErrConflict, e.ID, rid)
				}
				recordIDs = append(recordIDs, rid)
			}
		}
		basis, cites, err := sealEvidence(st, ev.Basis, ev.Citations, parents)
		if err != nil {
			return nil, err
		}
		if label = strings.TrimSpace(label); label == "" {
			var labels []string
			for _, e := range parents {
				labels = append(labels, e.Label)
			}
			label = strings.Join(labels, " + ")
		}
		if id = strings.TrimSpace(id); id == "" {
			id = "ent-merge-" + model.ShortHash(struct {
				Parents []string
				At      string
			}{entityIDs, at})
		}
		if st.EntityIndex(id) >= 0 {
			return nil, fmt.Errorf("%w: entity id %s is already in use", ErrConflict, id)
		}
		var parentIDs []string
		for _, p := range parents {
			i := st.EntityIndex(p.ID)
			st.Entities[i].Status = model.StatusMerged
			st.Entities[i].MergedInto = id
			st.Entities[i].UpdatedAt = at
			parentIDs = append(parentIDs, p.ID)
		}
		child = model.Entity{
			ID:        id,
			Label:     label,
			Kind:      parents[0].Kind,
			Status:    model.StatusActive,
			Origin:    "merge",
			RecordIDs: recordIDs,
			ParentIDs: parentIDs,
			Basis:     basis,
			Citations: cites,
			CreatedAt: at,
			UpdatedAt: at,
		}
		if err := model.ValidateEntity(child); err != nil {
			return nil, err
		}
		rev, err := st.AppendRevision(at, s.Actor, "merge", func(r *model.Revision) {
			r.InputIDs = parentIDs
			r.OutputIDs = []string{id}
			r.RecordIDs = recordIDs
			r.Basis = basis
			r.Citations = cites
		})
		if err != nil {
			return nil, err
		}
		for i := range st.Entities {
			if contains(parentIDs, st.Entities[i].ID) {
				st.Entities[i].RevisionID = rev.ID
			}
		}
		child.RevisionID = rev.ID
		st.Entities = append(st.Entities, child)
		return map[string]string{
			"merged": id, "parents": strings.Join(parentIDs, ","), "revision": rev.ID,
		}, nil
	})
	return child, err
}

// SplitRestore undoes the immediate merge that produced entityID. Parent
// nodes are reactivated with their original record sets, therefore restoring
// their exact timelines.
func (s *Service) SplitRestore(entityID string, ev EvidenceInput) ([]model.Entity, error) {
	var restored []model.Entity
	_, err := s.transact(false, "split-restore", entityID, func(st *model.State, at string) (map[string]string, error) {
		e, ok := st.EntityByID(entityID)
		if !ok {
			return nil, fmt.Errorf("%w: entity %s", model.ErrNotFound, entityID)
		}
		if e.Status != model.StatusActive {
			return nil, fmt.Errorf("%w: entity %s is %s, not active", ErrConflict, entityID, e.Status)
		}
		if e.Origin != "merge" || len(e.ParentIDs) == 0 {
			return nil, fmt.Errorf("%w: entity %s was not produced by a merge", ErrConflict, entityID)
		}
		var parents []model.Entity
		var union []string
		for _, pid := range e.ParentIDs {
			p, ok := st.EntityByID(pid)
			if !ok {
				return nil, fmt.Errorf("%w: parent entity %s", model.ErrNotFound, pid)
			}
			if p.Status != model.StatusMerged || p.MergedInto != entityID {
				return nil, fmt.Errorf("%w: parent %s is not currently merged into %s", ErrConflict, pid, entityID)
			}
			parents = append(parents, p)
			union = append(union, p.RecordIDs...)
		}
		if !sameStringSet(union, e.RecordIDs) {
			return nil, fmt.Errorf("%w: entity %s has been manually split; restore would duplicate records", ErrConflict, entityID)
		}
		basis, cites, err := sealEvidence(st, ev.Basis, ev.Citations, []model.Entity{e})
		if err != nil {
			return nil, err
		}
		var parentIDs []string
		for _, p := range parents {
			i := st.EntityIndex(p.ID)
			st.Entities[i].Status = model.StatusActive
			st.Entities[i].MergedInto = ""
			st.Entities[i].UpdatedAt = at
			parentIDs = append(parentIDs, p.ID)
			restored = append(restored, st.Entities[i])
		}
		ti := st.EntityIndex(entityID)
		st.Entities[ti].Status = model.StatusSplit
		st.Entities[ti].SplitInto = parentIDs
		st.Entities[ti].UpdatedAt = at
		rev, err := st.AppendRevision(at, s.Actor, "split-restore", func(r *model.Revision) {
			r.InputIDs = []string{entityID}
			r.OutputIDs = parentIDs
			r.RecordIDs = append([]string{}, e.RecordIDs...)
			r.Basis = basis
			r.Citations = cites
		})
		if err != nil {
			return nil, err
		}
		for i := range st.Entities {
			if st.Entities[i].ID == entityID {
				st.Entities[i].RevisionID = rev.ID
			}
		}
		for i := range restored {
			restored[i].RevisionID = rev.ID
		}
		return map[string]string{
			"split": entityID, "restored": strings.Join(parentIDs, ","), "revision": rev.ID,
		}, nil
	})
	return restored, err
}

// SplitExtract moves exact record observations into a new entity. The source
// entity keeps the remaining records, so both timelines are subsets of the
// original observations rather than invented allocations.
func (s *Service) SplitExtract(entityID string, recordIDs []string, label, id string, ev EvidenceInput) (model.Entity, error) {
	var child model.Entity
	_, err := s.transact(false, "split-extract", entityID, func(st *model.State, at string) (map[string]string, error) {
		e, ok := st.EntityByID(entityID)
		if !ok {
			return nil, fmt.Errorf("%w: entity %s", model.ErrNotFound, entityID)
		}
		if e.Status != model.StatusActive {
			return nil, fmt.Errorf("%w: entity %s is %s, not active", ErrConflict, entityID, e.Status)
		}
		if len(recordIDs) == 0 {
			return nil, fmt.Errorf("split requires at least one record id")
		}
		move := map[string]bool{}
		for _, rid := range recordIDs {
			rid = strings.TrimSpace(rid)
			if move[rid] {
				return nil, fmt.Errorf("record %s was supplied twice", rid)
			}
			move[rid] = true
			if !contains(e.RecordIDs, rid) {
				return nil, fmt.Errorf("%w: record %s is not in entity %s", ErrConflict, rid, entityID)
			}
		}
		if len(move) == len(e.RecordIDs) {
			return nil, fmt.Errorf("%w: extracting every record is a restore, not a split; use --restore", ErrConflict)
		}
		if label = strings.TrimSpace(label); label == "" {
			return nil, fmt.Errorf("split requires a non-empty --label")
		}
		if id = strings.TrimSpace(id); id == "" {
			id = "ent-split-" + model.ShortHash(struct {
				Parent  string
				Records []string
				At      string
			}{entityID, recordIDs, at})
		}
		if st.EntityIndex(id) >= 0 {
			return nil, fmt.Errorf("%w: entity id %s is already in use", ErrConflict, id)
		}
		basis, cites, err := sealEvidence(st, ev.Basis, ev.Citations, []model.Entity{e})
		if err != nil {
			return nil, err
		}
		var moved, remaining []string
		for _, rid := range e.RecordIDs {
			if move[rid] {
				moved = append(moved, rid)
				if _, ok := st.RecordByID(rid); !ok {
					return nil, fmt.Errorf("%w: missing record %s", ErrConflict, rid)
				}
			} else {
				remaining = append(remaining, rid)
			}
		}
		child = model.Entity{
			ID:        id,
			Label:     label,
			Kind:      e.Kind,
			Status:    model.StatusActive,
			Origin:    "split",
			RecordIDs: moved,
			ParentIDs: []string{entityID},
			Basis:     basis,
			Citations: cites,
			CreatedAt: at,
			UpdatedAt: at,
		}
		if err := model.ValidateEntity(child); err != nil {
			return nil, err
		}
		rev, err := st.AppendRevision(at, s.Actor, "split-extract", func(r *model.Revision) {
			r.InputIDs = []string{entityID}
			r.OutputIDs = []string{entityID, id}
			r.RecordIDs = moved
			r.Basis = basis
			r.Citations = cites
		})
		if err != nil {
			return nil, err
		}
		child.RevisionID = rev.ID
		for i := range st.Entities {
			if st.Entities[i].ID != entityID {
				continue
			}
			st.Entities[i].RecordIDs = remaining
			st.Entities[i].SplitInto = append(st.Entities[i].SplitInto, id)
			st.Entities[i].UpdatedAt = at
			st.Entities[i].RevisionID = rev.ID
		}
		st.Entities = append(st.Entities, child)
		return map[string]string{
			"split": entityID, "created": id, "movedRecords": fmt.Sprint(len(moved)), "revision": rev.ID,
		}, nil
	})
	return child, err
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as := append([]string{}, a...)
	bs := append([]string{}, b...)
	sort.Strings(as)
	sort.Strings(bs)
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

func contains(ss []string, v string) bool {
	for _, s := range ss {
		if s == v {
			return true
		}
	}
	return false
}
