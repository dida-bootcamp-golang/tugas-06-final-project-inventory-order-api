package usecase

import (
	"context"
	"crypto/subtle"
	"errors"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
	"inventory-order-api/internal/security"
)

func (u *usecase) Verify(ctx context.Context, token string) (entity.Principal, error) {
	// A. JWT validation and session retrieval
	claims, err := u.tokens.Parse(token)
	if errors.Is(err, security.ErrTokenExpired) {
		return entity.Principal{}, ErrTokenExpired
	}
	if err != nil {
		return entity.Principal{}, ErrUnauthorized
	}

	s, err := u.sessions.Get(ctx, claims.UserID)
	if errors.Is(err, entity.ErrNotFound) {
		return entity.Principal{}, ErrSessionRevoked
	}
	if err != nil {
		return entity.Principal{}, apperror.Unavailable(err)
	}

	// B. Session identity and expiration verification
	jtiOK := subtle.ConstantTimeCompare(
		[]byte(s.JTI),
		[]byte(claims.JTI),
	)
	tokenOK := subtle.ConstantTimeCompare(
		[]byte(s.Token.Reveal()),
		[]byte(token),
	)

	if jtiOK&tokenOK != 1 || !u.now().Before(s.ExpiresAt) {
		return entity.Principal{}, ErrSessionRevoked
	}

	// C. Current security-state verification
	st, err := u.users.GetSecurityState(ctx, claims.UserID)
	if err != nil && !errors.Is(err, entity.ErrNotFound) {
		return entity.Principal{}, apperror.Unavailable(err)
	}

	if err != nil || !st.IsActive || st.Version != s.SecurityVersion {
		u.discardSession(ctx, claims.UserID, claims.JTI)
		return entity.Principal{}, ErrSessionRevoked
	}

	return entity.Principal{
		UserID:      s.UserID,
		SessionID:   s.JTI,
		Roles:       s.Roles,
		Permissions: s.Permissions,
	}, nil
}
