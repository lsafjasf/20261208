package storage

import "errors"

// Get returns the current committed record. ok=false means the record does not
// exist (never created or deleted). Reads are lock-striped, wait-free relative
// to the single writer and always observe the latest durable commit.
func (s *Store) Get(key string) (view RecordView, ok bool) {
	s.mu.RLock()
	rec, exists := s.records[key]
	if !exists || rec.deleted {
		s.mu.RUnlock()
		return RecordView{}, false
	}
	data := append([]byte(nil), rec.data...)
	view = RecordView{Key: rec.key, Version: rec.version, Data: data}
	s.mu.RUnlock()
	return view, true
}

// Submit enqueues an optimistic, idempotent mutation and blocks until its
// durable outcome is available. Concurrent retries carrying the same
// idempotency key share one execution; retries after an outcome is durable
// return that exact outcome again.
//
// Boundedness: the queue has a fixed capacity. Under overload the call fails
// fast with ErrBusy rather than buffering without limit.
func (s *Store) Submit(req MutateRequest) (Outcome, error) {
	if err := validate(req, s.cfg); err != nil {
		return Outcome{}, err
	}
	// Backpressure before allocating a queue slot: retries of a known key are
	// always admitted even when the retention index is at its cap.
	if err := s.admitKey(req.IdempotencyKey); err != nil {
		s.noteRejected()
		return Outcome{}, err
	}
	j := &job{
		req:  req,
		done: make(chan jobResult, 1),
	}
	select {
	case s.jobs <- j:
	default:
		s.noteRejected()
		return Outcome{}, ErrBusy
	}
	res := <-j.done
	return res.outcome, res.err
}
func validate(req MutateRequest, cfg Config) error {
	if req.IdempotencyKey == "" {
		return ErrEmptyIdemKey
	}
	if len(req.IdempotencyKey) > MaxKeyLen || len(req.RecordKey) > MaxKeyLen {
		return ErrKeyTooLong
	}
	if req.Mutator == nil {
		return errors.New("mutator is required")
	}
	return nil
}

// Close stops accepting work, lets the writer drain, and closes the WAL.
func (s *Store) Close() error {
	close(s.quit)
	close(s.jobs)
	s.wg.Wait()
	return s.log.close()
}
