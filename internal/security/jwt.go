package security

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"inventory-order-api/internal/entity"
)

// Parse reports only these two errors so callers never see (or forward) library messages.
var (
	ErrTokenExpired = errors.New("token expired")
	ErrTokenInvalid = errors.New("token invalid")
)

const (
	minSecretBytes = 32
	clockLeeway    = 5 * time.Second
)

// TokenManager issues and verifies HS256 access tokens. The token proves identity only:
// roles and permissions live in the Redis session, never in the JWT.
type TokenManager struct {
	secret   []byte
	issuer   string
	audience string
	ttl      time.Duration
	now      func() time.Time
}

func NewTokenManager(secret []byte, issuer, audience string, ttl time.Duration) (*TokenManager, error) {
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("jwt secret must be at least %d bytes", minSecretBytes)
	}
	if issuer == "" || audience == "" || ttl <= 0 {
		return nil, errors.New("jwt issuer, audience and ttl are required")
	}
	return &TokenManager{secret: secret, issuer: issuer, audience: audience, ttl: ttl, now: time.Now}, nil
}

func (m *TokenManager) Issue(userID int64) (string, entity.TokenClaims, error) {
	if userID < 1 {
		return "", entity.TokenClaims{}, errors.New("invalid user id")
	}
	jti, err := uuid.NewV7()
	if err != nil {
		return "", entity.TokenClaims{}, err
	}
	// JWT dates have second precision; truncate so the returned claims equal what Parse will read.
	issued := m.now().Truncate(time.Second)
	expires := issued.Add(m.ttl)

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		ID:        jti.String(),
		Issuer:    m.issuer,
		Audience:  jwt.ClaimStrings{m.audience},
		IssuedAt:  jwt.NewNumericDate(issued),
		NotBefore: jwt.NewNumericDate(issued),
		ExpiresAt: jwt.NewNumericDate(expires),
	}).SignedString(m.secret)
	if err != nil {
		return "", entity.TokenClaims{}, err
	}
	return token, entity.TokenClaims{UserID: userID, JTI: jti.String(), IssuedAt: issued, ExpiresAt: expires}, nil
}

// Parse verifies signature, algorithm (HS256 only), issuer, audience, exp (required), nbf and iat,
// then checks that sub is a positive integer and jti is present.
func (m *TokenManager) Parse(token string) (entity.TokenClaims, error) {
	var c jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &c,
		func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithAudience(m.audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(clockLeeway),
		jwt.WithStrictDecoding(),
		jwt.WithTimeFunc(m.now),
	)
	switch {
	case errors.Is(err, jwt.ErrTokenExpired):
		return entity.TokenClaims{}, ErrTokenExpired
	case err != nil:
		return entity.TokenClaims{}, ErrTokenInvalid
	}

	userID, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil || userID < 1 || c.ID == "" || c.IssuedAt == nil || c.ExpiresAt == nil {
		return entity.TokenClaims{}, ErrTokenInvalid
	}
	return entity.TokenClaims{
		UserID:    userID,
		JTI:       c.ID,
		IssuedAt:  c.IssuedAt.Time,
		ExpiresAt: c.ExpiresAt.Time,
	}, nil
}
