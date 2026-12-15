package entity

import "time"

// Session is the server side record of the single active login of a user (Redis key auth:session:{id}).
// Roles and Permissions are a snapshot taken at login; SecurityVersion ties the snapshot to the
// database so any later authorization change invalidates it.
type Session struct {
	UserID          int64
	JTI             string
	Token           Secret
	SecurityVersion int64
	Roles           []string
	Permissions     []string
	IssuedAt        time.Time
	ExpiresAt       time.Time
}

// MarshalJSON fails on purpose: the Redis store uses its own storage record, and nothing else
// should ever serialize a session.
func (Session) MarshalJSON() ([]byte, error) { return nil, ErrNotSerializable }

// TokenClaims are the verified claims of a JWT, independent of the JWT library.
type TokenClaims struct {
	UserID    int64
	JTI       string
	IssuedAt  time.Time
	ExpiresAt time.Time
}
