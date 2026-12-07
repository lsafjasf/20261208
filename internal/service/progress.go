package service

import (
	"learninganalytics/internal/analytics"
	"learninganalytics/internal/models"
	"learninganalytics/internal/permissions"
)

// Progress returns period-over-period progress and aggregate weak points.
// Group-level access is required; sparse cohorts only expose band movement.
func (s *Service) Progress(user models.User, groupID, fromPeriod, toPeriod string,
) (analytics.Progress, error) {
	perm, _, ok := s.manager.Permission(user.ID)
	if !ok {
		return analytics.Progress{}, errUnknownUser
	}
	target := groupID + "/" + fromPeriod + "->" + toPeriod
	if !perm.AllowGranularity(models.GranularityGroup) {
		_ = s.logAccess(user, "progress", models.GranularityGroup, target, false,
			"group granularity exceeds role limit")
		return analytics.Progress{}, permissions.ErrDenied
	}
	if err := s.logAccess(user, "progress", models.GranularityGroup, target, true, ""); err != nil {
		return analytics.Progress{}, err
	}
	return s.analyzer.Progress(groupID, fromPeriod, toPeriod), nil
}
