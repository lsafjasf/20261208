package storage

import "sync/atomic"

// effectiveRecord resolves a record through the batch overlay first, then the
// committed state. Called only by the single writer goroutine.
func (s *Store) effectiveRecord(overlay map[string]*record, key string) (*record, bool) {
	if rec, ok := overlay[key]; ok {
		if rec.deleted {
			return nil, false
		}
		return rec, true
	}
	s.mu.RLock()
	rec, ok := s.records[key]
	s.mu.RUnlock()
	if !ok || rec.deleted {
		return nil, false
	}
	return rec, true
}

// execute runs OCC validation and the mutator against committed state plus the
// current batch overlay. It never mutates committed state: successful changes
// land in the overlay and become visible only after the batch fsync.
func (s *Store) execute(req MutateRequest, overlay map[string]*record) Outcome {
	rec, exists := s.effectiveRecord(overlay, req.RecordKey)
	currentVersion := uint64(0)
	var currentData []byte
	if exists {
		currentVersion = rec.version
		currentData = rec.data
	}

	versionMismatch := req.ExpectedVersion >= 0 && uint64(req.ExpectedVersion) != currentVersion
	createClash := req.ExpectedVersion < 0 && exists
	if versionMismatch || createClash {
		atomic.AddInt64(&s.statConflicts, 1)
		return Outcome{
			Status:  "conflict",
			Version: currentVersion,
			Data:    append([]byte(nil), currentData...),
		}
	}

	next, bizErr := req.Mutator(append([]byte(nil), currentData...))
	if bizErr != nil {
		atomic.AddInt64(&s.statBizErrors, 1)
		return Outcome{Status: "business_error", BizError: bizErr.Error()}
	}
	if len(next) > s.cfg.MaxDataBytes {
		atomic.AddInt64(&s.statBizErrors, 1)
		return Outcome{Status: "business_error", BizError: ErrDataTooLarge.Error()}
	}

	newVersion := currentVersion + 1
	staged := &record{
		key:     req.RecordKey,
		version: newVersion,
		deleted: false,
		data:    next,
	}
	overlay[req.RecordKey] = staged
	atomic.AddInt64(&s.statCommits, 1)
	return Outcome{
		Status:  "ok",
		Version: newVersion,
		Data:    append([]byte(nil), next...),
	}
}

// mergeOverlay publishes a durably committed batch into the visible state.
func (s *Store) mergeOverlay(overlay map[string]*record) {
	if len(overlay) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, staged := range overlay {
		r := *staged
		s.records[key] = &r
	}
}
