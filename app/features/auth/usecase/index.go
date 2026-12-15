package usecase

import (
	"context"
	"log/slog"
	"time"

	"inventory-order-api/internal/entity"
)

// Interfaces are defined here, by their consumer. Implementations:
//   UserRepository -> internal/repository/postgres.UserRepository
//   SessionStore   -> internal/repository/redisstore.SessionStore
//   PasswordHasher -> internal/security.PasswordHasher
//   TokenManager   -> internal/security.TokenManager

type UserRepository interface {
	CreateWithDefaultRole(ctx context.Context, name, email, passwordHash string) (entity.User, error)
	FindAuthByEmail(ctx context.Context, email string) (entity.AuthUser, error)
	FindByID(ctx context.Context, id int64) (entity.User, error)
	GetSecurityState(ctx context.Context, id int64) (entity.SecurityState, error)
}

type SessionStore interface {
	SaveIfNotOlder(ctx context.Context, s entity.Session, ttl time.Duration) (saved bool, err error)
	Get(ctx context.Context, userID int64) (entity.Session, error) // entity.ErrNotFound if missing or corrupt
	DeleteIfJTI(ctx context.Context, userID int64, jti string) (deleted bool, err error)
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
	CompareDummy(password string)
}

type TokenManager interface {
	Issue(userID int64) (string, entity.TokenClaims, error)
	Parse(token string) (entity.TokenClaims, error) // security.ErrTokenExpired or security.ErrTokenInvalid
}

type Usecase interface {
	Register(ctx context.Context, in RegisterInput) (entity.User, error)
	Login(ctx context.Context, in LoginInput) (LoginResult, error)
	Logout(ctx context.Context, p entity.Principal) error
	Me(ctx context.Context, p entity.Principal) (entity.User, error)
	// Verify implements middleware.SessionVerifier.
	Verify(ctx context.Context, token string) (entity.Principal, error)
}

// RegisterInput has no role, permission, status or version field: public registration cannot ask for them.
type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

type LoginInput struct {
	Email    string
	Password string
}

type LoginResult struct {
	AccessToken entity.Secret // the handler calls Reveal() exactly once, to build the response
	ExpiresAt   time.Time
	User        entity.User
}

// Password policy, measured in bytes (bcrypt's limit is 72 bytes, not 72 characters).
const (
	MinPasswordBytes = 8
	MaxPasswordBytes = 72
)

type usecase struct {
	users    UserRepository
	sessions SessionStore
	hasher   PasswordHasher
	tokens   TokenManager
	log      *slog.Logger
	now      func() time.Time
}

func New(users UserRepository, sessions SessionStore, hasher PasswordHasher, tokens TokenManager, log *slog.Logger) Usecase {
	return &usecase{
		users:    users,
		sessions: sessions,
		hasher:   hasher,
		tokens:   tokens,
		log:      log.With("feature", "auth"),
		now:      time.Now,
	}
}
