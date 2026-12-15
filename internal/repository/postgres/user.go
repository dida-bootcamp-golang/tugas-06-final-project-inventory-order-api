package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"inventory-order-api/internal/entity"
	model "inventory-order-api/internal/model/postgres"
)

// userSelect reads the user, its roles and its distinct permissions in ONE statement, so all of them
// come from the same snapshot as security_version. Role and permission codes cannot contain commas
// (CHECK constraints in migration 00001), which makes the comma-joined aggregates safe to split.
const userSelect = `u.id, u.name, u.email, u.is_active, u.security_version, u.created_at, u.updated_at,
	COALESCE((SELECT string_agg(r.code, ',' ORDER BY r.code)
		FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = u.id), '') AS roles,
	COALESCE((SELECT string_agg(DISTINCT p.code, ',' ORDER BY p.code)
		FROM user_roles ur
		JOIN role_permissions rp ON rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = u.id), '') AS permissions`

const (
	authByEmailSQL = `SELECT u.password_hash, ` + userSelect + ` FROM users u WHERE u.email = ?`
	byIDSQL        = `SELECT ` + userSelect + ` FROM users u WHERE u.id = ?`
	assignRoleSQL  = `INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE is_default`
)

type userRow struct {
	ID              int64
	Name            string
	Email           string
	PasswordHash    string // only filled by authByEmailSQL
	IsActive        bool
	SecurityVersion int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Roles           string
	Permissions     string
}

type UserRepository struct{ db *gorm.DB }

func NewUserRepository(db *gorm.DB) *UserRepository { return &UserRepository{db: db} }

// CreateWithDefaultRole inserts the user, assigns the is_default role and reads the result back,
// all in one transaction: an error always means nothing was stored.
func (r *UserRepository) CreateWithDefaultRole(ctx context.Context, name, email, passwordHash string) (entity.User, error) {
	var created entity.User
	err := conn(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		m := model.User{Name: name, Email: email, PasswordHash: passwordHash}
		if err := tx.Create(&m).Error; err != nil {
			return mapError(err, false)
		}
		res := tx.Exec(assignRoleSQL, m.ID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return fmt.Errorf("assign default role: %d default roles configured, want exactly 1", res.RowsAffected)
		}
		row, err := findUser(tx, byIDSQL, m.ID)
		if err != nil {
			return err
		}
		created = row.toEntity()
		return nil
	})
	if err != nil {
		return entity.User{}, err
	}
	return created, nil
}

func (r *UserRepository) FindAuthByEmail(ctx context.Context, email string) (entity.AuthUser, error) {
	row, err := findUser(conn(ctx, r.db), authByEmailSQL, email)
	if err != nil {
		return entity.AuthUser{}, err
	}
	return entity.AuthUser{
		User:            row.toEntity(),
		PasswordHash:    entity.Secret(row.PasswordHash),
		SecurityVersion: row.SecurityVersion,
	}, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id int64) (entity.User, error) {
	row, err := findUser(conn(ctx, r.db), byIDSQL, id)
	if err != nil {
		return entity.User{}, err
	}
	return row.toEntity(), nil
}

// GetSecurityState runs on every authenticated request, so it reads two columns by primary key only.
func (r *UserRepository) GetSecurityState(ctx context.Context, id int64) (entity.SecurityState, error) {
	var m model.User
	if err := conn(ctx, r.db).Select("is_active", "security_version").Take(&m, id).Error; err != nil {
		return entity.SecurityState{}, mapError(err, false)
	}
	return entity.SecurityState{IsActive: m.IsActive, Version: m.SecurityVersion}, nil
}

// findUser takes the connection explicitly so CreateWithDefaultRole can read through its own tx.
// Raw().Scan() reports zero rows as success, hence the RowsAffected check after the error check.
func findUser(db *gorm.DB, sql string, arg any) (userRow, error) {
	var row userRow
	res := db.Raw(sql, arg).Scan(&row)
	if res.Error != nil {
		return userRow{}, res.Error
	}
	if res.RowsAffected == 0 {
		return userRow{}, entity.ErrNotFound
	}
	return row, nil
}

func (row userRow) toEntity() entity.User {
	return entity.User{
		ID:          row.ID,
		Name:        row.Name,
		Email:       row.Email,
		IsActive:    row.IsActive,
		Roles:       splitCodes(row.Roles),
		Permissions: splitCodes(row.Permissions),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

// splitCodes turns the aggregate into a slice; strings.Split("", ",") would give [""].
func splitCodes(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}
