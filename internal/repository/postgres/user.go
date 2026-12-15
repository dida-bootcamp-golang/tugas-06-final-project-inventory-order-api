package postgres

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"inventory-order-api/internal/entity"
)

// errTODO marks the parts of T1 component 4 that are implemented by the project owner.
// Remove it when every method is done. Guide: docs/tasks/T1-walkthrough.md, "Komponen 4".
var errTODO = errors.New("TODO(T1-4): not implemented")

type UserRepository struct{ db *gorm.DB }

func NewUserRepository(db *gorm.DB) *UserRepository { return &UserRepository{db: db} }

// CreateWithDefaultRole inserts the user and assigns the role marked is_default (viewer) atomically.
// Steps:
//  1. conn(ctx, r.db).Transaction(func(tx *gorm.DB) error { ... })
//  2. inside: tx.Create(&model.User{Name, Email, PasswordHash}) -> mapError(err, false) (duplicate -> entity.ErrDuplicate)
//  3. tx.Exec("INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE is_default", m.ID)
//     RowsAffected must be exactly 1, otherwise return an error so the user row is rolled back.
//  4. after the transaction: load roles + permissions (helper below) and map to entity.User.
func (r *UserRepository) CreateWithDefaultRole(ctx context.Context, name, email, passwordHash string) (entity.User, error) {
	return entity.User{}, errTODO
}

// FindAuthByEmail returns the login view: user, password hash (as entity.Secret), security version,
// roles and DISTINCT permissions. Unknown email -> entity.ErrNotFound.
func (r *UserRepository) FindAuthByEmail(ctx context.Context, email string) (entity.AuthUser, error) {
	return entity.AuthUser{}, errTODO
}

// FindByID returns the public view for /me. Unknown id -> entity.ErrNotFound.
func (r *UserRepository) FindByID(ctx context.Context, id int64) (entity.User, error) {
	return entity.User{}, errTODO
}

// GetSecurityState runs on every authenticated request: select only is_active and security_version
// by primary key, nothing else. Unknown id -> entity.ErrNotFound.
func (r *UserRepository) GetSecurityState(ctx context.Context, id int64) (entity.SecurityState, error) {
	return entity.SecurityState{}, errTODO
}

// Suggested helper, used by the three read methods:
//
//	func (r *UserRepository) rolesAndPermissions(ctx context.Context, userID int64) (roles, perms []string, err error)
//
// with the two queries from docs/DATABASE.md (ORDER BY code, DISTINCT for permissions),
// executed through conn(ctx, r.db).Raw(sql, userID).Scan(&codes).
//
// And a mapper like toCategoryEntity:
//
//	func toUserEntity(m model.User, roles, perms []string) entity.User
