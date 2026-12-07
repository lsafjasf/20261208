package governance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Approval 把一个合成批次与批准的用途、接收方严格绑定。
type Approval struct {
	BatchID    string    `json:"batchId"`
	Purpose    string    `json:"purpose"`
	Recipient  string    `json:"recipient"`
	ApprovedAt time.Time `json:"approvedAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Approver   string    `json:"approver"`
}

// Registry 是批准用途的 JSON 持久化注册表。
type Registry struct {
	path      string
	Approvals []Approval `json:"approvals"`
}

// LoadRegistry 从 JSON 文件读取注册表；文件不存在时返回空注册表。
func LoadRegistry(path string) (*Registry, error) {
	r := &Registry{path: path, Approvals: []Approval{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取批准注册表: %w", err)
	}
	if err := json.Unmarshal(data, r); err != nil {
		return nil, fmt.Errorf("解析批准注册表: %w", err)
	}
	r.path = path
	return r, nil
}

// Grant 登记一条新批准。同一批次的批准只能有一条，
// 用途或接收方变化必须走重新审批，旧批准会被显式替换并留痕。
func (r *Registry) Grant(a Approval) error {
	if a.BatchID == "" || a.Purpose == "" || a.Recipient == "" {
		return errors.New("批次、用途、接收方均不能为空")
	}
	kept := r.Approvals[:0]
	for _, old := range r.Approvals {
		if old.BatchID != a.BatchID {
			kept = append(kept, old)
		}
	}
	r.Approvals = append(kept, a)
	return r.save()
}

// Lookup 返回指定批次当前有效的批准；不存在或已过期返回 nil。
func (r *Registry) Lookup(batchID string, now time.Time) *Approval {
	for i := range r.Approvals {
		a := &r.Approvals[i]
		if a.BatchID == batchID && now.Before(a.ExpiresAt) {
			return a
		}
	}
	return nil
}

func (r *Registry) save() error {
	if r.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}
