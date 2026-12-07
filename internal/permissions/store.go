package permissions

import (
	"sync"

	"learninganalytics/internal/models"
)

// AuthStore persists authorization-change events. Implementations are
// append-only.
type AuthStore interface {
	AppendAuthChange(models.AuthChangeEvent) error
	ListAuthChanges() ([]models.AuthChangeEvent, error)
}

// CacheInvalidator is the analytics cache as seen by the permission manager.
// A permission change must make every affected cache entry stale at once.
type CacheInvalidator interface {
	InvalidateAll()
	InvalidateUser(userID string)
}

type userState struct {
	User    models.User
	Version int64
	Perm    Permission
	Exports map[string]ExportGrant
}

// Manager keeps the effective permission of every user together with a
// monotonically increasing version per user. The version is the basis for
// immediate cache invalidation and re-authorization of old exports.
type Manager struct {
	mu      sync.RWMutex
	store   AuthStore
	cache   CacheInvalidator
	users   map[string]*userState
	counter int64
}

// NewManager creates a manager seeded from the given users.
func NewManager(store AuthStore, cache CacheInvalidator, users []models.User) (*Manager, error) {
	m := &Manager{
		store: store,
		cache: cache,
		users: make(map[string]*userState),
	}
	for _, user := range users {
		perm, err := ForRole(user.Role)
		if err != nil {
			return nil, err
		}
		m.counter++
		m.users[user.ID] = &userState{
			User:    user,
			Version: m.counter,
			Perm:    perm,
			Exports: make(map[string]ExportGrant),
		}
	}
	return m, nil
}

// Permission returns the current effective permission and its version.
func (m *Manager) Permission(userID string) (Permission, int64, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	state, ok := m.users[userID]
	if !ok {
		return Permission{}, 0, false
	}
	return state.Perm, state.Version, true
}
