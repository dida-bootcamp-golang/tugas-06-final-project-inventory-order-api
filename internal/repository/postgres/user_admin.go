package postgres

import (
	"context"
	"slices"

	"gorm.io/gorm"

	"inventory-order-api/internal/entity"
)

// Account and RBAC administration. Every method that changes what a user may do also bumps
// users.security_version in the same statement or transaction, which invalidates live sessions.

func (r *UserRepository) UpdateProfile(ctx context.Context, id int64, name, email string) (entity.User, error) {
	db := conn(ctx, r.db)
	res := db.Exec(`UPDATE users SET name = ?, email = ?, updated_at = now() WHERE id = ?`, name, email, id)
	if res.Error != nil {
		return entity.User{}, mapError(res.Error, false)
	}
	if res.RowsAffected == 0 {
		return entity.User{}, entity.ErrNotFound
	}
	row, err := findUser(db, byIDSQL, id)
	if err != nil {
		return entity.User{}, err
	}
	return row.toEntity(), nil
}

func (r *UserRepository) PasswordHash(ctx context.Context, id int64) (entity.Secret, error) {
	var row struct{ PasswordHash string }
	res := conn(ctx, r.db).Raw(`SELECT password_hash FROM users WHERE id = ?`, id).Scan(&row)
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected == 0 {
		return "", entity.ErrNotFound
	}
	return entity.Secret(row.PasswordHash), nil
}

func (r *UserRepository) SetPassword(ctx context.Context, id int64, hash string) error {
	return affectOne(conn(ctx, r.db).Exec(`UPDATE users SET password_hash = ?, security_version = security_version + 1,
		updated_at = now() WHERE id = ?`, hash, id))
}

func (r *UserRepository) SetActive(ctx context.Context, id int64, active bool) error {
	return affectOne(conn(ctx, r.db).Exec(`UPDATE users SET is_active = ?, security_version = security_version + 1,
		updated_at = now() WHERE id = ?`, active, id))
}

// LockAdminRole serializes every operation that can reduce the number of active admins.
// Each of them takes this lock first and re-counts admins before committing.
func (r *UserRepository) LockAdminRole(ctx context.Context) error {
	return conn(ctx, r.db).Exec(`SELECT id FROM roles WHERE code = ? FOR UPDATE`, entity.AdminRole).Error
}

func (r *UserRepository) CountActiveAdmins(ctx context.Context) (int64, error) {
	var n int64
	err := conn(ctx, r.db).Raw(`SELECT count(*) FROM users u
		JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id
		WHERE r.code = ? AND u.is_active`, entity.AdminRole).Scan(&n).Error
	return n, err
}

// ReplaceRoles sets the user's role set to exactly codes (already de-duplicated by the caller).
func (r *UserRepository) ReplaceRoles(ctx context.Context, userID int64, codes []string, assignedBy int64) error {
	db := conn(ctx, r.db)
	if err := requireAll(db, `SELECT count(*) FROM roles WHERE code IN ?`, codes); err != nil {
		return err
	}
	if err := affectOne(db.Exec(`UPDATE users SET security_version = security_version + 1, updated_at = now() WHERE id = ?`, userID)); err != nil {
		return err
	}
	if err := db.Exec(`DELETE FROM user_roles WHERE user_id = ?`, userID).Error; err != nil {
		return err
	}
	return db.Exec(`INSERT INTO user_roles (user_id, role_id, assigned_by) SELECT ?, id, ? FROM roles WHERE code IN ?`,
		userID, assignedBy, codes).Error
}

const roleSelect = `SELECT r.id, r.code, r.name, r.description, r.is_default,
	COALESCE((SELECT string_agg(p.code, ',' ORDER BY p.code) FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id WHERE rp.role_id = r.id), '') AS permissions
	FROM roles r`

type roleRow struct {
	ID          int64
	Code        string
	Name        string
	Description string
	IsDefault   bool
	Permissions string
}

func (row roleRow) toEntity() entity.Role {
	return entity.Role{ID: row.ID, Code: row.Code, Name: row.Name, Description: row.Description,
		IsDefault: row.IsDefault, Permissions: splitCodes(row.Permissions)}
}

func (r *UserRepository) ListRoles(ctx context.Context) ([]entity.Role, error) {
	var rows []roleRow
	if err := conn(ctx, r.db).Raw(roleSelect + ` ORDER BY r.id`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]entity.Role, len(rows))
	for i, row := range rows {
		out[i] = row.toEntity()
	}
	return out, nil
}

func (r *UserRepository) GetRole(ctx context.Context, id int64) (entity.Role, error) {
	var row roleRow
	res := conn(ctx, r.db).Raw(roleSelect+` WHERE r.id = ?`, id).Scan(&row)
	if res.Error != nil {
		return entity.Role{}, res.Error
	}
	if res.RowsAffected == 0 {
		return entity.Role{}, entity.ErrNotFound
	}
	return row.toEntity(), nil
}

// LockRole returns the role code and keeps the role row locked until the transaction ends.
func (r *UserRepository) LockRole(ctx context.Context, id int64) (string, error) {
	var row struct{ Code string }
	res := conn(ctx, r.db).Raw(`SELECT code FROM roles WHERE id = ? FOR UPDATE`, id).Scan(&row)
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected == 0 {
		return "", entity.ErrNotFound
	}
	return row.Code, nil
}

// ReplaceRolePermissions sets the role's permissions and bumps the version of every user holding the role.
// It returns those users so their sessions can be deleted after commit.
func (r *UserRepository) ReplaceRolePermissions(ctx context.Context, roleID int64, codes []string) ([]int64, error) {
	db := conn(ctx, r.db)
	if len(codes) > 0 {
		if err := requireAll(db, `SELECT count(*) FROM permissions WHERE code IN ?`, codes); err != nil {
			return nil, err
		}
	}
	if err := db.Exec(`DELETE FROM role_permissions WHERE role_id = ?`, roleID).Error; err != nil {
		return nil, err
	}
	if len(codes) > 0 {
		if err := db.Exec(`INSERT INTO role_permissions (role_id, permission_id) SELECT ?, id FROM permissions WHERE code IN ?`,
			roleID, codes).Error; err != nil {
			return nil, err
		}
	}
	var affected []int64
	err := db.Raw(`UPDATE users SET security_version = security_version + 1, updated_at = now()
		WHERE id IN (SELECT user_id FROM user_roles WHERE role_id = ?) RETURNING id`, roleID).Scan(&affected).Error
	return affected, err
}

func (r *UserRepository) ListUsers(ctx context.Context, f entity.UserFilter) ([]entity.User, int64, error) {
	filtered := func() *gorm.DB {
		q := conn(ctx, r.db).Table("users AS u")
		if f.Search != "" {
			p := likePattern(f.Search)
			q = q.Where("(u.name ILIKE ? OR u.email ILIKE ?)", p, p)
		}
		if f.Role != nil {
			q = q.Where(`EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
				WHERE ur.user_id = u.id AND r.code = ?)`, *f.Role)
		}
		if f.IsActive != nil {
			q = q.Where("u.is_active = ?", *f.IsActive)
		}
		return q
	}
	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []entity.User{}, 0, nil
	}
	var rows []userRow
	err := filtered().Select(userSelect).Clauses(orderBy(f.Sort)).Limit(f.Page.Limit).Offset(f.Page.Offset()).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]entity.User, len(rows))
	for i, row := range rows {
		out[i] = row.toEntity()
	}
	return out, total, nil
}

// requireAll fails with entity.ErrUnknownCode unless every code exists.
func requireAll(db *gorm.DB, countSQL string, codes []string) error {
	var n int64
	if err := db.Raw(countSQL, codes).Scan(&n).Error; err != nil {
		return err
	}
	if n != int64(len(slices.Compact(slices.Sorted(slices.Values(codes))))) {
		return entity.ErrUnknownCode
	}
	return nil
}

func affectOne(res *gorm.DB) error {
	if res.Error != nil {
		return mapError(res.Error, false)
	}
	if res.RowsAffected == 0 {
		return entity.ErrNotFound
	}
	return nil
}
