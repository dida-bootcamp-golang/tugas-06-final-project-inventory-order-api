//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"gorm.io/gorm"

	"inventory-order-api/internal/entity"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/testutil"
)

const fakeHash = "$2a$04$abcdefghijklmnopqrstuuJ6Q2uY1oV1N5n1y7m5v2c3t4w5x6y7z" // not a real credential

func countRows(t *testing.T, db *gorm.DB, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.Raw(sql, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestUserCreateAssignsOnlyDefaultRole(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)

	u, err := r.CreateWithDefaultRole(context.Background(), "Budi", "budi@example.test", fakeHash)
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 || !u.IsActive || u.Email != "budi@example.test" || u.CreatedAt.IsZero() {
		t.Fatalf("user = %+v", u)
	}
	if !slices.Equal(u.Roles, []string{"viewer"}) {
		t.Errorf("roles = %v, want [viewer]", u.Roles)
	}
	if !slices.Equal(u.Permissions, []string{"category.read", "product.read"}) {
		t.Errorf("permissions = %v", u.Permissions)
	}
	if v := countRows(t, db, "SELECT security_version FROM users WHERE id = ?", u.ID); v != 1 {
		t.Errorf("security_version = %d, want 1 (GORM zero-value trap)", v)
	}
}

func TestUserDuplicateEmail(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	ctx := context.Background()
	if _, err := r.CreateWithDefaultRole(ctx, "A", "dup@example.test", fakeHash); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateWithDefaultRole(ctx, "B", "dup@example.test", fakeHash); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("err = %v, want entity.ErrDuplicate", err)
	}
	if n := countRows(t, db, "SELECT count(*) FROM user_roles"); n != 1 {
		t.Errorf("user_roles = %d, want 1 (no orphan assignment)", n)
	}
}

// Normalization is the usecase's job; the database CHECK is the last line of defense.
func TestUserEmailMustBeNormalizedBeforeInsert(t *testing.T) {
	db := testutil.DB(t)
	if _, err := repo.NewUserRepository(db).CreateWithDefaultRole(context.Background(), "A", "Upper@Example.test", fakeHash); err == nil {
		t.Fatal("uppercase email must be rejected by the database CHECK")
	}
}

func TestUserCreateRollsBackWithoutDefaultRole(t *testing.T) {
	db := testutil.DB(t)
	if err := db.Exec("UPDATE roles SET is_default = false WHERE code = 'viewer'").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("UPDATE roles SET is_default = true WHERE code = 'viewer'") })

	if _, err := repo.NewUserRepository(db).CreateWithDefaultRole(context.Background(), "A", "a@example.test", fakeHash); err == nil {
		t.Fatal("expected an error when no default role exists")
	}
	if n := countRows(t, db, "SELECT count(*) FROM users"); n != 0 {
		t.Errorf("users = %d, want 0: user row must be rolled back", n)
	}
}

func TestFindAuthByEmailAggregatesRoles(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	ctx := context.Background()
	u, err := r.CreateWithDefaultRole(ctx, "Multi", "multi@example.test", fakeHash)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE code IN ('sales', 'warehouse')`, u.ID).Error; err != nil {
		t.Fatal(err)
	}

	a, err := r.FindAuthByEmail(ctx, "multi@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != u.ID || a.PasswordHash.Reveal() != fakeHash || a.SecurityVersion != 1 {
		t.Errorf("auth user = id %d version %d", a.ID, a.SecurityVersion)
	}
	if !slices.Equal(a.Roles, []string{"sales", "viewer", "warehouse"}) {
		t.Errorf("roles = %v", a.Roles)
	}
	if !slices.IsSorted(a.Permissions) || len(slices.Compact(slices.Clone(a.Permissions))) != len(a.Permissions) {
		t.Errorf("permissions must be sorted and distinct: %v", a.Permissions)
	}
	for _, want := range []string{"category.read", "category.write", "order.create", "inventory.adjust"} {
		if !slices.Contains(a.Permissions, want) {
			t.Errorf("missing %s in %v", want, a.Permissions)
		}
	}
	if slices.Contains(a.Permissions, "user.manage") {
		t.Error("non-admin user must not get user.manage")
	}

	byID, err := r.FindByID(ctx, u.ID)
	if err != nil || !slices.Equal(byID.Roles, a.Roles) || !slices.Equal(byID.Permissions, a.Permissions) {
		t.Errorf("FindByID = %+v, %v", byID, err)
	}
}

func TestUserNotFound(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	ctx := context.Background()
	if _, err := r.FindAuthByEmail(ctx, "nobody@example.test"); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("FindAuthByEmail: %v", err)
	}
	if _, err := r.FindByID(ctx, 999); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("FindByID: %v", err)
	}
	if _, err := r.GetSecurityState(ctx, 999); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("GetSecurityState: %v", err)
	}
}

func TestGetSecurityStateReflectsDatabase(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	ctx := context.Background()
	u, _ := r.CreateWithDefaultRole(ctx, "S", "s@example.test", fakeHash)

	s, err := r.GetSecurityState(ctx, u.ID)
	if err != nil || s != (entity.SecurityState{IsActive: true, Version: 1}) {
		t.Fatalf("state = %+v, %v", s, err)
	}
	db.Exec("UPDATE users SET is_active = false, security_version = security_version + 4 WHERE id = ?", u.ID)
	s, _ = r.GetSecurityState(ctx, u.ID)
	if s != (entity.SecurityState{IsActive: false, Version: 5}) {
		t.Errorf("state = %+v, want inactive v5", s)
	}
}

// Concurrent registrations with the same email: exactly one succeeds (the unique constraint decides).
func TestConcurrentRegistrationSameEmail(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = r.CreateWithDefaultRole(context.Background(), "Race", "race@example.test", fakeHash)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, entity.ErrDuplicate):
			t.Errorf("unexpected error %v", err)
		}
	}
	if ok != 1 || countRows(t, db, "SELECT count(*) FROM user_roles") != 1 {
		t.Errorf("successes = %d, want exactly 1 user and 1 role assignment", ok)
	}
}

func TestUserWithoutRolesHasEmptyNonNilSlices(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	ctx := context.Background()

	u, err := r.CreateWithDefaultRole(ctx, "Rina", "rina@example.test", fakeHash)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DELETE FROM user_roles WHERE user_id = ?", u.ID).Error; err != nil {
		t.Fatal(err)
	}

	got, err := r.FindByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := r.FindAuthByEmail(ctx, u.Email)
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string][]string{
		"FindByID roles": got.Roles, "FindByID permissions": got.Permissions,
		"FindAuthByEmail roles": auth.Roles, "FindAuthByEmail permissions": auth.Permissions,
	} {
		if s == nil || len(s) != 0 {
			t.Errorf("%s = %#v, want empty non-nil slice", name, s)
		}
	}
}

func TestUserDatabaseErrorIsNotNotFound(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	checks := map[string]error{}
	_, checks["FindAuthByEmail"] = r.FindAuthByEmail(ctx, "nobody@example.test")
	_, checks["FindByID"] = r.FindByID(ctx, 1)
	_, checks["GetSecurityState"] = r.GetSecurityState(ctx, 1)
	_, checks["CreateWithDefaultRole"] = r.CreateWithDefaultRole(ctx, "X", "x@example.test", fakeHash)
	for name, err := range checks {
		if err == nil || errors.Is(err, entity.ErrNotFound) {
			t.Errorf("%s with cancelled ctx: err = %v, want a non-NotFound error", name, err)
		}
	}
}

func TestUserCreateJoinsOuterTransaction(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewUserRepository(db)
	rollback := errors.New("rollback")

	err := repo.NewTxManager(db).WithinTx(context.Background(), func(ctx context.Context) error {
		if _, err := r.CreateWithDefaultRole(ctx, "Tono", "tono@example.test", fakeHash); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("err = %v", err)
	}
	if n := countRows(t, db, "SELECT count(*) FROM users"); n != 0 {
		t.Fatalf("users = %d after outer rollback, want 0", n)
	}
}
