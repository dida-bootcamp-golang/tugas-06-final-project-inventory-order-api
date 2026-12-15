package usecase

import (
	"context"
	"log/slog"

	"inventory-order-api/internal/entity"
)

// Repository: internal/repository/postgres.UserRepository satisfies it.
type Repository interface {
	FindByID(ctx context.Context, id int64) (entity.User, error)
	UpdateProfile(ctx context.Context, id int64, name, email string) (entity.User, error)
	PasswordHash(ctx context.Context, id int64) (entity.Secret, error)
	SetPassword(ctx context.Context, id int64, hash string) error
	SetActive(ctx context.Context, id int64, active bool) error
	LockAdminRole(ctx context.Context) error
	CountActiveAdmins(ctx context.Context) (int64, error)
	ReplaceRoles(ctx context.Context, userID int64, codes []string, assignedBy int64) error
	ListUsers(ctx context.Context, f entity.UserFilter) ([]entity.User, int64, error)
	ListRoles(ctx context.Context) ([]entity.Role, error)
	GetRole(ctx context.Context, id int64) (entity.Role, error)
	LockRole(ctx context.Context, id int64) (string, error)
	ReplaceRolePermissions(ctx context.Context, roleID int64, codes []string) ([]int64, error)
}

// Sessions: internal/repository/redisstore.SessionStore satisfies it.
type Sessions interface {
	Revoke(ctx context.Context, userIDs ...int64) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Usecase interface {
	Profile(ctx context.Context, userID int64) (entity.User, error)
	UpdateProfile(ctx context.Context, userID int64, name, email string) (entity.User, error)
	ChangePassword(ctx context.Context, userID int64, current, next string) error
	ListUsers(ctx context.Context, f entity.UserFilter) ([]entity.User, int64, error)
	GetUser(ctx context.Context, id int64) (entity.User, error)
	SetStatus(ctx context.Context, actorID, id int64, active bool) (entity.User, error)
	ReplaceRoles(ctx context.Context, actorID, id int64, codes []string) (entity.User, error)
	ListRoles(ctx context.Context) ([]entity.Role, error)
	ReplaceRolePermissions(ctx context.Context, roleID int64, codes []string) (entity.Role, error)
}

type usecase struct {
	repo     Repository
	sessions Sessions
	hasher   PasswordHasher
	tx       TxManager
	log      *slog.Logger
}

func New(repo Repository, sessions Sessions, hasher PasswordHasher, tx TxManager, log *slog.Logger) Usecase {
	return &usecase{repo: repo, sessions: sessions, hasher: hasher, tx: tx, log: log.With("feature", "user")}
}
