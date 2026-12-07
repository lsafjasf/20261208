package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"nlqlineage/internal/ledger"
	"nlqlineage/internal/mockengine"
	"nlqlineage/internal/model"
	"nlqlineage/internal/reconcile"
)

// Service 编排自然语言请求到可发布版本的全过程，并维护状态投影。
type Service struct {
	mu        sync.Mutex
	book      *ledger.Ledger
	state     *ProjectedState
	statePath string
}

// OpenService 打开账本并重建投影。
func OpenService(dir string) (*Service, error) {
	book, err := ledger.Open(dir)
	if err != nil {
		return nil, err
	}
	state := project(book.Events())
	return &Service{
		book:      book,
		state:     state,
		statePath: filepath.Join(dir, "state.json"),
	}, nil
}

// IngestResult 是请求接入后的回放与对照汇总。
type IngestResult struct {
	LineageID   string                 `json:"lineage_id"`
	Request     model.Request          `json:"request"`
	Replays     []model.ReplayResult   `json:"replays"`
	Blocking    []model.PublishBlocked `json:"blocking"`
	Publishable []string               `json:"publishable_candidate_ids"`
}

// Ingest 接收请求，对每个候选在本地 mock 上回放并做口径对照，事件写入账本。
func (s *Service) Ingest(req model.Request) (IngestResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(req.ID) == "" {
		return IngestResult{}, fmt.Errorf("请求缺少 id")
	}
	if len(req.Candidates) == 0 {
		return IngestResult{}, fmt.Errorf("请求 %s 没有候选查询", req.ID)
	}
	req.CreatedAt = time.Now().UTC()
	lineageID := s.deriveLineageID(req)
	if _, exists := s.state.Lineages[lineageID]; exists {
		return IngestResult{}, fmt.Errorf("请求 %s 的血缘 %s 已存在，请使用新版本请求", req.ID, lineageID)
	}

	if _, err := s.book.Append(model.EventRequestIngested, lineageID,
		map[string]any{"request": req}); err != nil {
		return IngestResult{}, err
	}

	result := IngestResult{LineageID: lineageID, Request: req}
	for _, cand := range req.Candidates {
		rr, err := mockengine.Replay(cand, req.Rows, time.Now())
		if err != nil {
			return IngestResult{}, fmt.Errorf("候选 %s 回放失败: %w", cand.ID, err)
		}
		rr.Reconcile = reconcile.Compare(rr)
		if _, err := s.book.Append(model.EventCandidateReplayed, lineageID,
			map[string]any{"replay": rr}); err != nil {
			return IngestResult{}, err
		}
		result.Replays = append(result.Replays, rr)
		if rr.Reconcile.Publishable {
			result.Publishable = append(result.Publishable, cand.ID)
		} else {
			result.Blocking = append(result.Blocking, model.PublishBlocked{
				CandidateID: cand.ID,
				Reasons:     rr.Reconcile.Reasons,
				Conflicts:   rr.Reconcile.Conflicts,
				BlockedAt:   time.Now().UTC(),
			})
		}
	}
	if err := s.refresh(); err != nil {
		return IngestResult{}, err
	}
	return result, nil
}

func (s *Service) deriveLineageID(req model.Request) string {
	raw := req.ID + "|" + req.Text + "|" + req.CreatedAt.UTC().Format(time.RFC3339Nano)
	sum := sha256.Sum256([]byte(raw))
	return "lin-" + req.ID + "-" + hex.EncodeToString(sum[:])[:10]
}

func (s *Service) refresh() error {
	s.state = project(s.book.Events())
	return ledger.WriteJSONAtomic(s.statePath, s.state)
}

// Lineage 返回某条血缘的当前投影。
func (s *Service) Lineage(lineageID string) (*LineageState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ls, ok := s.state.Lineages[lineageID]
	if !ok {
		return nil, fmt.Errorf("血缘 %s 不存在", lineageID)
	}
	return ls, nil
}

// Lineages 返回所有血缘 ID（排序）。
func (s *Service) Lineages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.state.Lineages))
	for id := range s.state.Lineages {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// DataDir 返回账本与快照所在目录。
func (s *Service) DataDir() string {
	return s.book.Dir()
}
