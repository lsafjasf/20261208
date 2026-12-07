package store

import (
	"fmt"
	"sync"
	"time"

	"exportguard/internal/model"
	"exportguard/internal/permission"
)

const approvalsFile = "approvals.json"

// ApprovalStore 持久化例外审批。
type ApprovalStore struct {
	fs    *FileStore
	mu    sync.Mutex
	items []model.ExceptionApproval
}

// NewApprovalStore 从数据目录加载审批文件。
func NewApprovalStore(fs *FileStore) (*ApprovalStore, error) {
	s := &ApprovalStore{fs: fs}
	found, err := fs.readJSON(approvalsFile, &s.items)
	if err != nil {
		return nil, fmt.Errorf("load approvals: %w", err)
	}
	if !found {
		s.items = []model.ExceptionApproval{}
	}
	return s, nil
}

// Create 新增审批并落盘。
func (s *ApprovalStore) Create(a model.ExceptionApproval) (model.ExceptionApproval, error) {
	if a.ID == "" {
		return a, fmt.Errorf("approval id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.items {
		if existing.ID == a.ID {
			return a, fmt.Errorf("approval %q already exists", a.ID)
		}
	}
	s.items = append(s.items, a)
	if err := s.fs.writeJSON(approvalsFile, s.items); err != nil {
		return a, err
	}
	return a, nil
}

// List 返回审批副本，可按需包含已过期项。
func (s *ApprovalStore) List(includeExpired bool, now time.Time) []model.ExceptionApproval {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.ExceptionApproval, 0, len(s.items))
	for _, a := range s.items {
		if !includeExpired && a.IsExpiredAt(now) {
			continue
		}
		out = append(out, a)
	}
	return out
}

// FindValid 返回在 now 时刻对指定查询维度有效的审批。
// 维度必须与审批绑定的维度集合完全一致（不多不少），避免一份
// 宽泛审批被用于其他查询。
func (s *ApprovalStore) FindValid(
	tenantID, role, datasetID string,
	dimensions []string,
	now time.Time,
) (model.ExceptionApproval, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	want := permission.SortedDimensions(dimensions)
	var matched model.ExceptionApproval
	found := false
	for _, a := range s.items {
		if a.TenantID != tenantID || a.Role != role || a.DatasetID != datasetID {
			continue
		}
		if !equalDimensions(want, permission.SortedDimensions(a.Dimensions)) {
			continue
		}
		if !a.IsValidAt(now) {
			// 过期或未生效的审批不能放行：调用方会回到最小样本量判断。
			continue
		}
		if !found || a.ValidUntil < matched.ValidUntil {
			matched = a
			found = true
		}
	}
	return matched, found
}

// Revoke 吊销审批并落盘。
func (s *ApprovalStore) Revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			s.items[i].Revoked = true
			return s.fs.writeJSON(approvalsFile, s.items)
		}
	}
	return fmt.Errorf("approval %q not found", id)
}

func equalDimensions(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
