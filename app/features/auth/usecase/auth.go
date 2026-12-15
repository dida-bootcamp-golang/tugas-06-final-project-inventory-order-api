package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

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
	// A. Authentication
	a, err := u.users.FindAuthByEmail(ctx, normalizeEmail(in.Email))
	if errors.Is(err, entity.ErrNotFound) {
		u.hasher.CompareDummy(in.Password)
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, apperror.Unavailable(err)
	}
	if !u.hasher.Compare(a.PasswordHash.Reveal(), in.Password) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if !a.IsActive {
		return LoginResult{}, ErrAccountDisabled
	}

	// B. JWT issuance and session persistence
	token, claims, err := u.tokens.Issue(a.ID)
	if err != nil {
		return LoginResult{}, apperror.Internal(err)
	}

	ttl := claims.ExpiresAt.Sub(u.now())
	if ttl <= 0 {
		return LoginResult{}, apperror.Internal(
			errors.New("issued token is already expired"),
		)
	}

	s := entity.Session{
		UserID:          a.ID,
		JTI:             claims.JTI,
		Token:           entity.Secret(token),
		SecurityVersion: a.SecurityVersion,
		Roles:           a.Roles,
		Permissions:     a.Permissions,
		IssuedAt:        claims.IssuedAt,
		ExpiresAt:       claims.ExpiresAt,
	}

	saved, err := u.sessions.SaveIfNotOlder(ctx, s, ttl)
	if err != nil {
		return LoginResult{}, apperror.Unavailable(err)
	}
	if !saved {
		return LoginResult{}, ErrLoginRetry
	}

	// C. Security-state revalidation
	st, err := u.users.GetSecurityState(ctx, a.ID)
	if err != nil || !st.IsActive || st.Version != a.SecurityVersion {
		u.discardSession(ctx, a.ID, claims.JTI)

		if err != nil {
			return LoginResult{}, apperror.Unavailable(err)
		}

		return LoginResult{}, ErrLoginRetry
	}

	return LoginResult{
		AccessToken: entity.Secret(token),
		ExpiresAt:   claims.ExpiresAt,
		User:        a.User,
	}, nil
}

// discardSession removes only the matching session (R4/R8).
// Cleanup continues after request cancellation with a bounded timeout.
func (u *usecase) discardSession(ctx context.Context, userID int64, jti string) {
	cleanupCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		2*time.Second,
	)
	defer cancel()

	if _, err := u.sessions.DeleteIfJTI(cleanupCtx, userID, jti); err != nil {
		u.log.WarnContext(ctx, "session cleanup failed",
			"user_id", userID,
			"error", err,
		)
	}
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
