package usecase

import (
	"context"

	"inventory-order-api/internal/entity"
)

// Verify runs on every protected request. The six steps are in docs/SECURITY.md:
//  1. (header parsing is done by middleware.Authenticate)
//  2. tokens.Parse: security.ErrTokenExpired -> ErrTokenExpired, anything else -> ErrUnauthorized
//  3. sessions.Get(claims.UserID): entity.ErrNotFound -> ErrSessionRevoked, other error -> apperror.Unavailable
//  4. constant-time compare of jti and token with the stored session -> ErrSessionRevoked on mismatch
//     (crypto/subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1; compare s.Token.Reveal() with token)
//  5. users.GetSecurityState: error -> Unavailable (ErrNotFound -> ErrSessionRevoked);
//     inactive or version != session.SecurityVersion -> ErrSessionRevoked
//     (optional cleanup: u.sessions.DeleteIfJTI(ctx, claims.UserID, claims.JTI), never another jti: R8)
//  6. build entity.Principal from the session snapshot
//
// It must fail closed: on any error return a zero Principal.
func (u *usecase) Verify(ctx context.Context, token string) (entity.Principal, error) {
	return entity.Principal{}, errTODO
}
