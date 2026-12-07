// Package service orchestrates permission checks, analytics and the
// append-only audit trail.
package service

import (
	"errors"
	"time"

	"learninganalytics/internal/analytics"
	"learninganalytics/internal/models"
	"learninganalytics/internal/permissions"
)

// AccessStore persists the immutable access trail.
type AccessStore interface {
	AppendAccess(models.AccessEvent) error
	ListAccess() ([]models.AccessEvent, error)
}

// Service is the application entry point used by the demo command and tests.
type Service struct {
	manager  *permissions.Manager
	analyzer *analytics.Analyzer
	access   AccessStore
	now      func() time.Time
}

// New wires the permission manager, analyzer and access trail.
func New(manager *permissions.Manager, analyzer *analytics.Analyzer, access AccessStore) *Service {
	return &Service{
		manager:  manager,
		analyzer: analyzer,
		access:   access,
		now:      time.Now,
	}
}

func (s *Service) logAccess(user models.User, action string, granularity models.Granularity,
	target string, allowed bool, reason string,
) error {
	return s.access.AppendAccess(models.AccessEvent{
		At:          s.now().UTC(),
		ActorID:     user.ID,
		ActorRole:   user.Role,
		Action:      action,
		Granularity: granularity,
		Target:      target,
		Allowed:     allowed,
		Reason:      reason,
	})
}

var errUnknownUser = errors.New("unknown user")

// Query runs an aggregation at the requested granularity. The role limits the
// granularity; sparse cohorts are reduced to intervals inside the analyzer.
func (s *Service) Query(user models.User, granularity models.Granularity, groupID, period string,
) (models.IntervalResult, error) {
	perm, version, ok := s.manager.Permission(user.ID)
	if !ok {
		return models.IntervalResult{}, errUnknownUser
	}
	target := groupID + "/" + period
	if !perm.AllowGranularity(granularity) {
		_ = s.logAccess(user, "query", granularity, target, false, "granularity exceeds role limit")
		return models.IntervalResult{}, permissions.ErrDenied
	}
	if err := s.logAccess(user, "query", granularity, target, true, ""); err != nil {
		return models.IntervalResult{}, err
	}
	return s.analyzer.Aggregate(user, perm, version, granularity, groupID, period)
}
