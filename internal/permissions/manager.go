package permissions

import (
	"errors"
	"fmt"
	"time"

	"learninganalytics/internal/models"
)

// ExportGrant is the authorization attached to an exported summary. It pins
// the permission version that was current when the export was authorized:
// once the user's permission version moves on, the grant can no longer be
// used and the summary must be re-authorized.
type ExportGrant struct {
	ExportID     string    `json:"exportId"`
	Scope        string    `json:"scope"`
	PermVersion  int64     `json:"permVersion"`
	AuthorizedAt time.Time `json:"authorizedAt"`
}

// ErrUnknownUser is returned when a user id is not registered.
var ErrUnknownUser = errors.New("unknown user")

// ErrStaleExport means an export was authorized under an older permission
// version and must be re-authorized before use.
var ErrStaleExport = errors.New("export authorization stale, re-authorization required")

// GrantExport authorizes an export under the current permission. The grant
// is valid only while the user's permission version stays unchanged.
func (m *Manager) GrantExport(actorID, exportID, scope string, at time.Time) (ExportGrant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, ok := m.users[actorID]
	if !ok {
		return ExportGrant{}, ErrUnknownUser
	}
	if !state.Perm.AllowExport() {
		return ExportGrant{}, ErrDenied
	}
	grant := ExportGrant{
		ExportID:     exportID,
		Scope:        scope,
		PermVersion:  state.Version,
		AuthorizedAt: at,
	}
	state.Exports[exportID] = grant
	return grant, nil
}

// VerifyExport checks that an existing export still matches the current
// permission version. A permission change forces re-authorization.
func (m *Manager) VerifyExport(actorID, exportID string) (ExportGrant, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	state, ok := m.users[actorID]
	if !ok {
		return ExportGrant{}, ErrUnknownUser
	}
	grant, ok := state.Exports[exportID]
	if !ok {
		return ExportGrant{}, errors.New("export not authorized: " + exportID)
	}
	if grant.PermVersion != state.Version {
		return grant, fmt.Errorf("%w: export %s authorized at version %d, current version %d",
			ErrStaleExport, exportID, grant.PermVersion, state.Version)
	}
	return grant, nil
}

// ChangeRole applies a role change, bumps the permission version, records the
// change, and invalidates the affected user's cache immediately.
func (m *Manager) ChangeRole(actorID, targetID string, newRole models.Role, at time.Time, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, ok := m.users[targetID]
	if !ok {
		return ErrUnknownUser
	}
	newPerm, err := ForRole(newRole)
	if err != nil {
		return err
	}
	oldRole := state.User.Role
	state.User.Role = newRole
	state.Perm = newPerm
	m.counter++
	state.Version = m.counter

	event := models.AuthChangeEvent{
		Seq:         state.Version,
		At:          at,
		ActorID:     actorID,
		TargetID:    targetID,
		OldRole:     oldRole,
		NewRole:     newRole,
		GrantExport: newPerm.AllowExport(),
		GrantDetail: newPerm.AllowDrillDown(),
		NewVersion:  state.Version,
		Reason:      reason,
	}
	if err := m.store.AppendAuthChange(event); err != nil {
		return err
	}
	m.cache.InvalidateUser(targetID)
	return nil
}
