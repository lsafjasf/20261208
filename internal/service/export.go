package service

import (
	"errors"

	"learninganalytics/internal/models"
	"learninganalytics/internal/permissions"
)

// AuthorizeExport grants an export under the current permission version.
// Export scope is judged separately from detail access.
func (s *Service) AuthorizeExport(user models.User, exportID, scope string) (permissions.ExportGrant, error) {
	perm, _, ok := s.manager.Permission(user.ID)
	if !ok {
		return permissions.ExportGrant{}, errUnknownUser
	}
	if !perm.AllowExport() {
		_ = s.logAccess(user, "export-authorize", "", scope, false, "export not allowed for role")
		return permissions.ExportGrant{}, permissions.ErrDenied
	}
	grant, err := s.manager.GrantExport(user.ID, exportID, scope, s.now().UTC())
	if err != nil {
		_ = s.logAccess(user, "export-authorize", "", scope, false, err.Error())
		return permissions.ExportGrant{}, err
	}
	_ = s.logAccess(user, "export-authorize", "", scope, true, "")
	return grant, nil
}

// UseExport verifies that an already exported summary is still authorized.
// A permission change invalidates the grant and forces re-authorization.
func (s *Service) UseExport(user models.User, exportID string) error {
	_, err := s.manager.VerifyExport(user.ID, exportID)
	if err != nil {
		if errors.Is(err, permissions.ErrStaleExport) {
			_ = s.logAccess(user, "export-use", "", exportID, false, "stale after permission change")
		} else {
			_ = s.logAccess(user, "export-use", "", exportID, false, err.Error())
		}
		return err
	}
	return s.logAccess(user, "export-use", "", exportID, true, "")
}

// DrillDown requests per-student detail. Detail permission is judged
// independently of export scope, and sparse cohorts never expose detail.
func (s *Service) DrillDown(user models.User, groupID, period string) (models.IntervalResult, error) {
	perm, version, ok := s.manager.Permission(user.ID)
	if !ok {
		return models.IntervalResult{}, errUnknownUser
	}
	target := groupID + "/" + period
	if !perm.AllowDrillDown() {
		_ = s.logAccess(user, "drilldown", models.GranularityStudent, target, false, "detail permission missing")
		return models.IntervalResult{}, permissions.ErrDenied
	}
	if err := s.logAccess(user, "drilldown", models.GranularityStudent, target, true, ""); err != nil {
		return models.IntervalResult{}, err
	}
	return s.analyzer.Aggregate(user, perm, version, models.GranularityStudent, groupID, period)
}

// ChangeRole applies a permission change. The manager bumps the version,
// appends the authorization record and invalidates the user's cache; old
// export grants are revoked as part of the same operation.
func (s *Service) ChangeRole(actor models.User, targetID string, newRole models.Role, reason string) error {
	if err := s.manager.ChangeRole(actor.ID, targetID, newRole, s.now().UTC(), reason); err != nil {
		return err
	}
	return s.logAccess(actor, "permission-change", "", targetID, true, reason)
}

// AccessTrail exposes history read-only. There is intentionally no delete.
func (s *Service) AccessTrail() ([]models.AccessEvent, error) {
	return s.access.ListAccess()
}
