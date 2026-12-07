package evidencepack

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

const authzLedger = "authorizations.json"

// Grant records that a grantee may access a package in one of the roles
// "viewer" (download) or "auditor" (download plus supplement review).
type Grant struct {
	GrantID   string    `json:"grant_id"`
	PackageID string    `json:"package_id"`
	Grantee   string    `json:"grantee"`
	Role      string    `json:"role"`
	GrantedAt time.Time `json:"granted_at"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

var validRoles = map[string]bool{"viewer": true, "auditor": true}

// GrantAccess appends an authorization to the separate authorization ledger.
// Package directories are never opened or modified.
func (s *Store) GrantAccess(pkgID, grantee, role string, now, expires time.Time) (*Grant, error) {
	if pkgID == "" || grantee == "" {
		return nil, errors.New("证据包 ID 和被授权方均不能为空")
	}
	if !validRoles[role] {
		return nil, fmt.Errorf("非法角色 %q（允许 viewer/auditor）", role)
	}
	if !s.Has(pkgID) {
		return nil, fmt.Errorf("证据包不存在: %s", pkgID)
	}

	var grants []Grant
	if err := s.loadLedger(authzLedger, &grants); err != nil {
		return nil, err
	}
	for _, g := range grants {
		if g.PackageID == pkgID && g.Grantee == grantee && g.Role == role {
			return nil, fmt.Errorf("%w: %s 对 %s 的 %s 授权已存在", ErrExists, grantee, pkgID, role)
		}
	}

	grant := Grant{
		GrantID:   fmt.Sprintf("grant-%s-%s-%s", pkgID, grantee, role),
		PackageID: pkgID,
		Grantee:   grantee,
		Role:      role,
		GrantedAt: now.UTC(),
		ExpiresAt: expires.UTC(),
	}
	grants = append(grants, grant)
	sort.Slice(grants, func(i, j int) bool {
		if grants[i].PackageID != grants[j].PackageID {
			return grants[i].PackageID < grants[j].PackageID
		}
		return grants[i].Grantee < grants[j].Grantee
	})
	if err := s.appendLedger(authzLedger, grants); err != nil {
		return nil, err
	}
	return &grant, nil
}

// CanAccess reports whether grantee currently holds a non-expired grant.
func (s *Store) CanAccess(pkgID, grantee string, now time.Time) (bool, error) {
	var grants []Grant
	if err := s.loadLedger(authzLedger, &grants); err != nil {
		return false, err
	}
	now = now.UTC()
	for _, g := range grants {
		if g.PackageID != pkgID || g.Grantee != grantee {
			continue
		}
		if !g.ExpiresAt.IsZero() && !now.Before(g.ExpiresAt) {
			continue
		}
		return true, nil
	}
	return false, nil
}

// Grants returns the full authorization ledger, optionally filtered by package.
func (s *Store) Grants(pkgID string) ([]Grant, error) {
	var grants []Grant
	if err := s.loadLedger(authzLedger, &grants); err != nil {
		return nil, err
	}
	if pkgID == "" {
		return grants, nil
	}
	var out []Grant
	for _, g := range grants {
		if g.PackageID == pkgID {
			out = append(out, g)
		}
	}
	return out, nil
}
