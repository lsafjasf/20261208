package permissions

import (
	"errors"

	"learninganalytics/internal/models"
)

// ErrDenied is returned when a role is not allowed to perform an action at
// the requested granularity.
var ErrDenied = errors.New("permission denied")

// Permission is the effective capability set of one user. Export scope and
// detail (drill-down) access are judged independently on purpose.
type Permission struct {
	Role           models.Role        `json:"role"`
	MaxGranularity models.Granularity `json:"maxGranularity"`
	CanExport      bool               `json:"canExport"`
	CanDrillDown   bool               `json:"canDrillDown"`
}

// rolePolicy is the static role policy expressed only with Go 1.24 standard
// library types. Aggregation granularity is constrained per role here.
var rolePolicy = map[models.Role]Permission{
	models.RoleAdmin: {
		Role:           models.RoleAdmin,
		MaxGranularity: models.GranularityStudent,
		CanExport:      true,
		CanDrillDown:   true,
	},
	models.RoleTeacher: {
		Role:           models.RoleTeacher,
		MaxGranularity: models.GranularityGroup,
		CanExport:      true,
		CanDrillDown:   false,
	},
	models.RoleStudent: {
		Role:           models.RoleStudent,
		MaxGranularity: models.GranularityPeriod,
		CanExport:      false,
		CanDrillDown:   false,
	},
}

// ForRole returns the policy attached to a role.
func ForRole(role models.Role) (Permission, error) {
	policy, ok := rolePolicy[role]
	if !ok {
		return Permission{}, errors.Join(ErrDenied, errors.New("unknown role: "+string(role)))
	}
	return policy, nil
}

// AllowGranularity reports whether the permission may aggregate at g. The
// requested level must not exceed the role's maximum level.
func (p Permission) AllowGranularity(g models.Granularity) bool {
	return g.Level() > 0 && g.Level() <= p.MaxGranularity.Level()
}

// AllowExport judges export scope separately from detail access.
func (p Permission) AllowExport() bool { return p.CanExport }

// AllowDrillDown judges detail access separately from export scope.
func (p Permission) AllowDrillDown() bool { return p.CanDrillDown }
