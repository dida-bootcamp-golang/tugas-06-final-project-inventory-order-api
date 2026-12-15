package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

// Password policy in bytes, the same as registration (bcrypt reads at most 72 bytes).
const (
	minPasswordBytes = 8
	maxPasswordBytes = 72
)

var (
	ErrUserNotFound           = apperror.NotFound("USER_NOT_FOUND", "user not found")
	ErrRoleNotFound           = apperror.NotFound("ROLE_NOT_FOUND", "role not found")
	ErrEmailTaken             = apperror.Conflict("EMAIL_TAKEN", "email is already registered")
	ErrInvalidCurrentPassword = apperror.BusinessRule("INVALID_CURRENT_PASSWORD", "current password is incorrect")
	ErrLastAdmin              = apperror.BusinessRule("LAST_ADMIN", "at least one active administrator must remain")
	ErrCannotDeactivateSelf   = apperror.BusinessRule("CANNOT_DEACTIVATE_SELF", "you cannot deactivate your own account")
	ErrUnknownCode            = apperror.BusinessRule("UNKNOWN_CODE", "one or more role or permission codes do not exist")
	ErrAdminRoleLocked        = apperror.BusinessRule("ADMIN_ROLE_LOCKED", "the admin role always has every permission")
	ErrInvalidPassword        = &apperror.Error{
		Kind: apperror.KindValidation, Code: "INVALID_PASSWORD", Message: "validation failed",
		Details: []apperror.FieldError{{Field: "new_password", Message: "must be between 8 and 72 bytes"}},
	}
)

func (u *usecase) Profile(ctx context.Context, userID int64) (entity.User, error) {
	return u.GetUser(ctx, userID)
}

func (u *usecase) UpdateProfile(ctx context.Context, userID int64, name, email string) (entity.User, error) {
	var user entity.User
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		user, err = u.repo.UpdateProfile(ctx, userID, strings.Join(strings.Fields(name), " "), strings.ToLower(strings.TrimSpace(email)))
		return err
	})
	if err != nil {
		return entity.User{}, translate(err)
	}
	u.log.InfoContext(ctx, "profile updated", "op", "user.profile_update", "user_id", userID)
	return user, nil
}

// ChangePassword verifies the current password, stores the new hash and bumps security_version in one
// UPDATE: every existing token of this user is rejected from the next request on.
func (u *usecase) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	if n := len(next); n < minPasswordBytes || n > maxPasswordBytes {
		return ErrInvalidPassword
	}
	hash, err := u.repo.PasswordHash(ctx, userID)
	if err != nil {
		return translate(err)
	}
	if !u.hasher.Compare(hash.Reveal(), current) {
		return ErrInvalidCurrentPassword
	}
	newHash, err := u.hasher.Hash(next)
	if err != nil {
		return apperror.Internal(err)
	}
	if err := u.repo.SetPassword(ctx, userID, newHash); err != nil {
		return translate(err)
	}
	u.revoke(ctx, userID)
	u.log.InfoContext(ctx, "password changed", "op", "user.password_change", "user_id", userID)
	return nil
}

func (u *usecase) ListUsers(ctx context.Context, f entity.UserFilter) ([]entity.User, int64, error) {
	items, total, err := u.repo.ListUsers(ctx, f)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	return items, total, nil
}

func (u *usecase) GetUser(ctx context.Context, id int64) (entity.User, error) {
	user, err := u.repo.FindByID(ctx, id)
	if err != nil {
		return entity.User{}, translate(err)
	}
	return user, nil
}

func (u *usecase) SetStatus(ctx context.Context, actorID, id int64, active bool) (entity.User, error) {
	if !active && actorID == id {
		return entity.User{}, ErrCannotDeactivateSelf
	}
	err := u.withAdminGuard(ctx, func(ctx context.Context) error { return u.repo.SetActive(ctx, id, active) })
	if err != nil {
		return entity.User{}, translate(err)
	}
	u.revoke(ctx, id)
	u.log.InfoContext(ctx, "user status changed", "op", "user.status", "user_id", id, "is_active", active, "actor_id", actorID)
	return u.GetUser(ctx, id)
}

func (u *usecase) ReplaceRoles(ctx context.Context, actorID, id int64, codes []string) (entity.User, error) {
	codes = slices.Compact(slices.Sorted(slices.Values(codes)))
	err := u.withAdminGuard(ctx, func(ctx context.Context) error { return u.repo.ReplaceRoles(ctx, id, codes, actorID) })
	if err != nil {
		return entity.User{}, translate(err)
	}
	u.revoke(ctx, id)
	u.log.InfoContext(ctx, "user roles replaced", "op", "user.roles", "user_id", id, "roles", codes, "actor_id", actorID)
	return u.GetUser(ctx, id)
}

// withAdminGuard runs fn in a transaction holding the admin role lock and rolls back if no active admin
// would remain. The lock makes concurrent "remove the other admin" requests run one after another.
func (u *usecase) withAdminGuard(ctx context.Context, fn func(ctx context.Context) error) error {
	return u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := u.repo.LockAdminRole(ctx); err != nil {
			return err
		}
		if err := fn(ctx); err != nil {
			return err
		}
		n, err := u.repo.CountActiveAdmins(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrLastAdmin
		}
		return nil
	})
}

func (u *usecase) ListRoles(ctx context.Context) ([]entity.Role, error) {
	roles, err := u.repo.ListRoles(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return roles, nil
}

// ReplaceRolePermissions bumps the version of every holder of the role in the same transaction,
// so all of them must log in again and receive the new permission snapshot.
func (u *usecase) ReplaceRolePermissions(ctx context.Context, roleID int64, codes []string) (entity.Role, error) {
	codes = slices.Compact(slices.Sorted(slices.Values(codes)))
	var affected []int64
	var role entity.Role
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		code, err := u.repo.LockRole(ctx, roleID)
		if err != nil {
			return err
		}
		if code == entity.AdminRole {
			return ErrAdminRoleLocked
		}
		if affected, err = u.repo.ReplaceRolePermissions(ctx, roleID, codes); err != nil {
			return err
		}
		role, err = u.repo.GetRole(ctx, roleID)
		return err
	})
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return entity.Role{}, ErrRoleNotFound
		}
		return entity.Role{}, translate(err)
	}
	u.revoke(ctx, affected...)
	u.log.InfoContext(ctx, "role permissions replaced", "op", "role.permissions", "role_id", roleID, "affected_users", len(affected))
	return role, nil
}

// revoke deletes sessions after commit. A failure is only logged: the bumped security_version
// already makes every old session fail verification.
func (u *usecase) revoke(ctx context.Context, userIDs ...int64) {
	if len(userIDs) == 0 {
		return
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := u.sessions.Revoke(cctx, userIDs...); err != nil {
		u.log.WarnContext(ctx, "session revoke failed; sessions stay rejected by security_version", "users", len(userIDs), "error", err)
	}
}

func translate(err error) error {
	var appErr *apperror.Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, entity.ErrNotFound):
		return ErrUserNotFound
	case errors.Is(err, entity.ErrDuplicate):
		return ErrEmailTaken
	case errors.Is(err, entity.ErrUnknownCode):
		return ErrUnknownCode
	default:
		return apperror.Internal(err)
	}
}
