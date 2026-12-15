package usecase

import (
	"context"
	"errors"

	"inventory-order-api/internal/entity"
)

// errTODO marks T1 component 6, implemented by the project owner. Remove when done.
// Spec: docs/tasks/T1-walkthrough.md "Komponen 6"; behaviour: auth_test.go.
var errTODO = errors.New("TODO(T1-6): not implemented")

// Register: normalize email (trim + lowercase) and name, enforce the byte-length password policy,
// hash, then users.CreateWithDefaultRole. entity.ErrDuplicate -> ErrEmailTaken; other errors -> apperror.Internal.
func (u *usecase) Register(ctx context.Context, in RegisterInput) (entity.User, error) {
	return entity.User{}, errTODO
}

// Login: see the flow in T1-walkthrough.md. Order matters:
// find -> (dummy compare | compare) -> active? -> issue -> SaveIfNotOlder -> re-check security state.
func (u *usecase) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	return LoginResult{}, errTODO
}

// Logout: sessions.DeleteIfJTI(p.UserID, p.SessionID). Store error -> apperror.Unavailable.
func (u *usecase) Logout(ctx context.Context, p entity.Principal) error {
	return errTODO
}

// Me: users.FindByID(p.UserID). entity.ErrNotFound -> ErrSessionRevoked; other errors -> apperror.Unavailable.
func (u *usecase) Me(ctx context.Context, p entity.Principal) (entity.User, error) {
	return entity.User{}, errTODO
}
