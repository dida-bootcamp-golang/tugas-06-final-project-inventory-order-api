package entity

import "slices"

// Principal is the authenticated caller, built by the session middleware from a verified
// JWT and its Redis session. Permissions are the de-duplicated union of all the user's roles.
type Principal struct {
	UserID      int64
	SessionID   string // JWT jti
	Roles       []string
	Permissions []string
}

func (p Principal) Can(permission string) bool { return slices.Contains(p.Permissions, permission) }
