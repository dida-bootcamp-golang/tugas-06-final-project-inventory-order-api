package entity

import (
	"errors"
	"time"
)

// ErrNotSerializable is returned when an entity that carries credentials is passed to encoding/json.
var ErrNotSerializable = errors.New("entity contains credentials and must not be serialized")

// User is the account as the rest of the application sees it. Safe to map into response DTOs.
type User struct {
	ID          int64
	Name        string
	Email       string
	IsActive    bool
	Roles       []string // role codes, sorted
	Permissions []string // distinct permission codes from all roles, sorted
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AuthUser is the login view of an account: User plus the credential and the security version
// that the session is bound to. Only the auth usecase uses it; it never reaches a handler.
type AuthUser struct {
	User
	PasswordHash    Secret
	SecurityVersion int64
}

// MarshalJSON fails on purpose so an AuthUser can never be written into an HTTP response.
func (AuthUser) MarshalJSON() ([]byte, error) { return nil, ErrNotSerializable }

// SecurityState is what the session middleware re-checks in PostgreSQL on every request.
type SecurityState struct {
	IsActive bool
	Version  int64
}
