package store

import (
	"context"
	"fmt"
	"time"

	"loadforecast/internal/domain"
)

// Snapshot 返回所有预测版本的拷贝。
func (s *Store) Snapshot(ctx context.Context) []domain.ForecastVersion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.ForecastVersion, len(s.versions))
	copy(out, s.versions)
	return out
}

// CurveState 返回指定曲线的当前状态。
func (s *Store) CurveState(ctx context.Context, curveID string) (domain.CurveState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, ok := s.curves[curveID]
	if !ok {
		return domain.CurveState{}, fmt.Errorf("%w: curve %s", ErrNotFound, curveID)
	}
	return st, nil
}

// Version 按版本号读取不可变版本。
func (s *Store) Version(ctx context.Context, version int64) (domain.ForecastVersion, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.versions {
		if v.Version == version {
			return v, nil
		}
	}
	return domain.ForecastVersion{}, fmt.Errorf("%w: version %d", ErrNotFound, version)
}

// LatestVersion 返回曲线最新版本对象。
func (s *Store) LatestVersion(ctx context.Context, curveID string) (domain.ForecastVersion, error) {
	st, err := s.CurveState(ctx, curveID)
	if err != nil {
		return domain.ForecastVersion{}, err
	}
	return s.Version(ctx, st.LatestVersion)
}

// VersionsOf 返回一条曲线的完整版本链（按版本号升序）。
func (s *Store) VersionsOf(ctx context.Context, curveID string) []domain.ForecastVersion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.ForecastVersion
	for _, v := range s.versions {
		if v.CurveID == curveID {
			out = append(out, v)
		}
	}
	return out
}

// ApprovalsOf 返回一条曲线的全部审批记录。
func (s *Store) ApprovalsOf(ctx context.Context, curveID string) []domain.ApprovalRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.ApprovalRecord
	for _, a := range s.approvals {
		if a.CurveID == curveID {
			out = append(out, a)
		}
	}
	return out
}

// AllApprovals 返回全部审批记录（按写入顺序）。
func (s *Store) AllApprovals(ctx context.Context) []domain.ApprovalRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.ApprovalRecord, len(s.approvals))
	copy(out, s.approvals)
	return out
}

// Observations 返回全部实际观测（按写入顺序）。
func (s *Store) Observations(ctx context.Context) []domain.Observation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Observation, len(s.observations))
	copy(out, s.observations)
	return out
}

// LineageOf 返回一条曲线的全部继承关系条目。
func (s *Store) LineageOf(ctx context.Context, curveID string) []domain.LineageEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.LineageEntry
	for _, e := range s.lineage {
		if e.CurveID == curveID {
			out = append(out, e)
		}
	}
	return out
}

// NextID 生成流程编号，例如审批单号。
func (s *Store) NextID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("%s-%04d", prefix, s.idCounter)
}

// Commit 原子地追加一个新版本及其继承关系，并推进曲线状态。
func (s *Store) Commit(
	ctx context.Context,
	version domain.ForecastVersion,
	lineage domain.LineageEntry,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if version.Version <= 0 {
		version.Version = s.nextVersion + 1
	}
	if s.nextVersion < version.Version {
		s.nextVersion = version.Version
	}
	lineage.ChildVersion = version.Version
	s.versions = append(s.versions, version)
	s.lineage = append(s.lineage, lineage)
	s.curves[version.CurveID] = domain.CurveState{
		CurveID:       version.CurveID,
		LatestVersion: version.Version,
		Locked:        version.Locked,
	}
	return s.saveAll()
}

// AppendObservation 追加一条实际观测并落盘。
func (s *Store) AppendObservation(ctx context.Context, obs domain.Observation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observations = append(s.observations, obs)
	return s.saveAll()
}

// AppendApproval 追加审批记录并落盘。
func (s *Store) AppendApproval(ctx context.Context, rec domain.ApprovalRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approvals = append(s.approvals, rec)
	return s.saveAll()
}

// MarkApprovalRevoked 更新审批记录的撤销留痕。
func (s *Store) MarkApprovalRevoked(
	ctx context.Context,
	approvalID string,
	revokeVersion int64,
	note string,
	at time.Time,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.approvals {
		if s.approvals[i].ID == approvalID {
			s.approvals[i].Revoked = true
			s.approvals[i].RevokeVersion = revokeVersion
			s.approvals[i].RevokeNote = note
			s.approvals[i].RevokedAt = at
			return s.saveAll()
		}
	}
	return fmt.Errorf("%w: approval %s", ErrNotFound, approvalID)
}
