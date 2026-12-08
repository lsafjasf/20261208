package storage

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Sentinel errors. ErrConflict is an expected business outcome, not a fault:
// the record changed between read and commit, so no write was applied and no
// side effect happened. ErrBusy means the bounded submit queue is full.
var (
	ErrConflict     = errors.New("optimistic concurrency conflict")
	ErrBusy         = errors.New("server busy: submit queue full")
	ErrKeyTooLong   = errors.New("idempotency or record key too long")
	ErrDataTooLarge = errors.New("record payload too large")
	ErrStoreClosed  = errors.New("store closed")
	ErrEmptyIdemKey = errors.New("idempotency key is required")
	ErrIdemLimit    = errors.New("idempotency retention limit reached; retry existing keys or wait for TTL expiry")
)

// MaxKeyLen bounds individual key sizes so pathological inputs cannot inflate
// memory or WAL frames. Payloads are capped separately via Config.
const MaxKeyLen = 1 << 14 // 16 KiB

type record struct {
	key     string
	version uint64
	deleted bool
	data    []byte
}

type dedupEntry struct {
	key       string
	expiresAt int64 // unix milliseconds
	outcome   []byte
}

// Config captures every resource bound so the store cannot grow without limit.
type Config struct {
	// DataDir holds the WAL and snapshot files.
	DataDir string

	// MaxQueue is the hard cap on in-flight commits. Submissions beyond this
	// fail immediately with ErrBusy instead of queueing unbounded memory.
	MaxQueue int

	// GroupMaxWait is the maximum time a commit waits to coalesce with
	// concurrent commits behind a single fsync. Bounds added p99 latency.
	GroupMaxWait time.Duration

	// GroupMaxBatch caps how many commits one fsync may serve.
	GroupMaxBatch int

	// DedupTTL is how long an idempotency key remains replayable after its
	// terminal outcome. After TTL the key may be reused by a new request.
	DedupTTL time.Duration

	// DedupCacheEntries bounds the in-memory idempotency index. The durable
	// index remains authoritative; evicted entries are reloaded from disk on
	// access rather than silently losing exactly-once protection.
	DedupCacheEntries int

	// CompactionWALBytes triggers a snapshot + WAL rewrite above this size.
	CompactionWALBytes int64

	// MaxDataBytes caps a single record payload.
	MaxDataBytes int
}

// DefaultConfig returns conservative, bounded defaults.
func DefaultConfig(dataDir string) Config {
	return Config{
		DataDir:            dataDir,
		MaxQueue:           4096,
		GroupMaxWait:       2 * time.Millisecond,
		GroupMaxBatch:      512,
		DedupTTL:           24 * time.Hour,
		DedupCacheEntries:  100_000,
		CompactionWALBytes: 8 << 20,
		MaxDataBytes:       1 << 20,
	}
}

// RecordView is the committed state returned by reads.
type RecordView struct {
	Key     string
	Version uint64
	Data    []byte
}

// MutateRequest is an optimistic read-modify-write submission.
//
// IdempotencyKey makes the whole submission exactly-once across retries,
// disconnects and restarts. ExpectedVersion is the version the client read;
// -1 means "create only, fail if the key already exists". Mutator is applied
// only when the version still matches and the key has not been seen.
type MutateRequest struct {
	IdempotencyKey  string
	RecordKey       string
	ExpectedVersion int64
	Mutator         func(current []byte) (next []byte, bizErr error)
}

// Outcome is the deterministic result of one submission, identical on every
// replay of the same idempotency key.
type Outcome struct {
	// Status is "ok", "conflict" or "business_error".
	Status string
	// Version/Data describe the record after an ok commit; on conflict they
	// describe the current committed record so the client can reconcile.
	Version uint64
	Data    []byte
	// BizError is the mutator's error text when Status == "business_error".
	BizError string
}

// IsConflict reports whether the outcome was an optimistic-lock conflict.
func (o Outcome) IsConflict() bool { return o.Status == "conflict" }

type job struct {
	req  MutateRequest
	done chan jobResult
}

type jobResult struct {
	outcome    Outcome
	err        error
	replay     bool
	sharedWith int // index of the leader job for folded duplicates
	persisted  bool
}

// Store is a durable, optimistic-concurrency, exactly-once key-value store.
type Store struct {
	cfg Config

	mu      sync.RWMutex
	records map[string]*record

	// inFlight dedupes concurrent retries of the same idempotency key before
	// they reach the durable index.
	inFlight map[string][]*job

	// dedupCache is the bounded in-memory idempotency index; dedup holds the
	// full durable set loaded from snapshot/WAL.
	dedup      map[string]dedupEntry
	dedupOrder []string // simple insertion-order eviction list

	jobs chan *job
	wg   sync.WaitGroup
	quit chan struct{}

	log *wal

	lastSeq  uint64
	walBytes int64

	// dedupMu guards the durable idempotency index, which is also read on the
	// Submit path for fast replay and backpressure decisions.
	dedupMu sync.RWMutex

	statMu            sync.Mutex
	statCommits       int64
	statReplays       int64
	statConflicts     int64
	statBizErrors     int64
	statRejectedBusy  int64
	statBatchSizes    []int
	statCommitLatency []time.Duration
}

// Open recovers state from disk and starts the single writer goroutine. There
// is exactly one writer, so commit ordering is a total order and deterministic.
func Open(cfg Config) (*Store, error) {
	if err := ensureDataDir(cfg.DataDir); err != nil {
		return nil, err
	}
	if err := removeStaleTmpSnapshots(cfg.DataDir); err != nil {
		return nil, err
	}
	snapSeq, snap, _, err := readSnapshot(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	w, err := openWAL(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	s := &Store{
		cfg:      cfg,
		records:  make(map[string]*record, len(snap.records)),
		inFlight: map[string][]*job{},
		dedup:    snap.dedup,
		jobs:     make(chan *job, cfg.MaxQueue),
		quit:     make(chan struct{}),
		log:      w,
	}
	for k, rec := range snap.records {
		r := rec
		s.records[k] = &r
	}
	s.dedupOrder = make([]string, 0, len(s.dedup))
	for k := range s.dedup {
		s.dedupOrder = append(s.dedupOrder, k)
	}
	if err := s.recoverWAL(snapSeq); err != nil {
		w.close()
		return nil, err
	}
	s.wg.Add(1)
	go s.writerLoop()
	return s, nil
}

var _ = context.Background
