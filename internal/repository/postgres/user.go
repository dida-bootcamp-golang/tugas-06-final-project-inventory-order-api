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
// Steps (all inside conn(ctx, r.db).Transaction(func(tx *gorm.DB) error { ... })):
//  1. tx.Create(&model.User{Name, Email, PasswordHash}) -> mapError(err, false) (23505 -> entity.ErrDuplicate)
//  2. tx.Exec("INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE is_default", m.ID)
//     RowsAffected must be exactly 1, otherwise return an error so the user row is rolled back.
//  3. read the created user with the SAME tx (findUser(tx, ...)), not r.db after commit:
//     a failed read then rolls back too, so "error returned" always means "nothing was stored".
func (r *UserRepository) CreateWithDefaultRole(ctx context.Context, name, email, passwordHash string) (entity.User, error) {
	return entity.User{}, errTODO
}

// FindAuthByEmail returns the login view: user, password hash (wrapped in entity.Secret), security version,
// roles and DISTINCT permissions, all from ONE statement (one snapshot). Unknown email -> entity.ErrNotFound.
func (r *UserRepository) FindAuthByEmail(ctx context.Context, email string) (entity.AuthUser, error) {
	return entity.AuthUser{}, errTODO
}

// FindByID returns the public view for /me. Same statement shape, but never selects password_hash.
// Unknown id -> entity.ErrNotFound.
func (r *UserRepository) FindByID(ctx context.Context, id int64) (entity.User, error) {
	return entity.User{}, errTODO
}

// GetSecurityState runs on every authenticated request: select only is_active and security_version
// by primary key, nothing else. Unknown id -> entity.ErrNotFound.
func (r *UserRepository) GetSecurityState(ctx context.Context, id int64) (entity.SecurityState, error) {
	return entity.SecurityState{}, errTODO
}

// Suggested shape (see docs/tasks/T1-walkthrough.md, "Komponen 4"):
//
//	const userSelect = `...columns + two string_agg subqueries...`         // internal constants only
//	const authByEmailSQL = `SELECT u.password_hash, ` + userSelect + ` FROM users u WHERE u.email = ?`
//	const byIDSQL = `SELECT ` + userSelect + ` FROM users u WHERE u.id = ?`
//
//	type userRow struct { ...columns...; PasswordHash string; Roles, Permissions string }
//	func findUser(db *gorm.DB, sql string, arg any) (userRow, error) // Raw().Scan(); RowsAffected == 0 -> ErrNotFound
//	func (row userRow) toEntity() entity.User                         // "" -> []string{}, else strings.Split(..., ",")
