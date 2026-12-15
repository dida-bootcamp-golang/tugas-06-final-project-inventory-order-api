package usecase

import (
	"context"
	"errors"
	"strings"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

// errTODO marks the parts of T1 component 6 implemented by the project owner (Login, Verify).
// Remove when done. Behaviour: auth_test.go.
var errTODO = errors.New("TODO(T1-6): not implemented")

func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (u *usecase) Register(ctx context.Context, in RegisterInput) (entity.User, error) {
	// len() counts bytes, which is what bcrypt limits; counting characters would let "é"×37 (74 bytes) through.
	if n := len(in.Password); n < MinPasswordBytes || n > MaxPasswordBytes {
		return entity.User{}, ErrInvalidPassword
	}
	hash, err := u.hasher.Hash(in.Password)
	if err != nil {
		return entity.User{}, apperror.Internal(err)
	}
	name := strings.Join(strings.Fields(in.Name), " ")
	user, err := u.users.CreateWithDefaultRole(ctx, name, normalizeEmail(in.Email), hash)
	switch {
	case err == nil:
		return user, nil
	case errors.Is(err, entity.ErrDuplicate): // the unique index decides, so concurrent registrations are safe
		return entity.User{}, ErrEmailTaken
	default:
		return entity.User{}, apperror.Internal(err)
	}
}

// Login, in this order (auth_test.go is the spec):
//  1. a, err := u.users.FindAuthByEmail(ctx, normalizeEmail(in.Email))
//     ErrNotFound -> u.hasher.CompareDummy(in.Password); return ErrInvalidCredentials
//     other error  -> apperror.Unavailable(err)
//  2. !u.hasher.Compare(a.PasswordHash.Reveal(), in.Password) -> ErrInvalidCredentials
//  3. !a.IsActive -> ErrAccountDisabled   (only AFTER the password check, so status is not revealed)
//  4. token, claims, err := u.tokens.Issue(a.ID)                      error -> apperror.Internal
//  5. ttl := claims.ExpiresAt.Sub(u.now()); build entity.Session from a (roles, perms, version) + claims
//  6. saved, err := u.sessions.SaveIfNotOlder(ctx, s, ttl)          error -> Unavailable; !saved -> ErrLoginRetry
//  7. st, err := u.users.GetSecurityState(ctx, a.ID)
//     error, or !st.IsActive, or st.Version != a.SecurityVersion:
//     u.sessions.DeleteIfJTI(ctx, a.ID, claims.JTI) (only OUR jti), then Unavailable / ErrLoginRetry
//  8. return LoginResult{AccessToken: entity.Secret(token), ExpiresAt: claims.ExpiresAt, User: a.User}
func (u *usecase) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	return LoginResult{}, errTODO
}

// Logout removes the session only if it is still the caller's (R2): an old token cannot delete a newer login.
func (u *usecase) Logout(ctx context.Context, p entity.Principal) error {
	if _, err := u.sessions.DeleteIfJTI(ctx, p.UserID, p.SessionID); err != nil {
		return apperror.Unavailable(err)
	}
	return nil
}

func (u *usecase) Me(ctx context.Context, p entity.Principal) (entity.User, error) {
	user, err := u.users.FindByID(ctx, p.UserID)
	switch {
	case err == nil:
		return user, nil
	case errors.Is(err, entity.ErrNotFound):
		return entity.User{}, ErrSessionRevoked
	default:
		return entity.User{}, apperror.Unavailable(err)
	}
}
