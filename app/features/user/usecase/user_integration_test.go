//go:build integration

package usecase_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	auth "inventory-order-api/app/features/auth/usecase"
	"inventory-order-api/app/features/user/usecase"
	"inventory-order-api/common/apperror"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/repository/redisstore"
	"inventory-order-api/internal/security"
	"inventory-order-api/internal/testutil"
)

const password = "test-only-Pass#1"

type brokenSessions struct{ calls int }

func (b *brokenSessions) Revoke(context.Context, ...int64) error {
	b.calls++
	return errors.New("redis: connection refused")
}

type env struct {
	db     *gorm.DB
	rdb    *redis.Client
	auth   auth.Usecase
	users  usecase.Usecase
	broken *brokenSessions
	admin  int64
}

// setup wires the real auth usecase (real Redis sessions) with a user usecase whose Redis revoke always fails.
func setup(t *testing.T) env {
	t.Helper()
	db, rdb := testutil.DB(t), testutil.Redis(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hasher, _ := security.NewPasswordHasher(4)
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	tokens, _ := security.NewTokenManager(secret, "test", "test", 15*time.Minute)
	users := repo.NewUserRepository(db)
	e := env{db: db, rdb: rdb, broken: &brokenSessions{}}
	e.auth = auth.New(users, redisstore.NewSessionStore(rdb), hasher, tokens, log)
	e.users = usecase.New(users, e.broken, hasher, repo.NewTxManager(db), log)
	e.admin = e.newUser(t, "admin@example.test")
	if err := db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE code = 'admin'`, e.admin).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

func (e env) newUser(t *testing.T, email string) int64 {
	t.Helper()
	u, err := e.auth.Register(context.Background(), auth.RegisterInput{Name: "User", Email: email, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func (e env) token(t *testing.T, email string) string {
	t.Helper()
	res, err := e.auth.Login(context.Background(), auth.LoginInput{Email: email, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	tok := res.AccessToken.Reveal()
	if _, err := e.auth.Verify(context.Background(), tok); err != nil {
		t.Fatal(err)
	}
	return tok
}

// wantStale checks that the session is still in Redis (the revoke failed) yet the token is rejected,
// because Verify compares the session's security_version with the bumped one in PostgreSQL.
func (e env) wantStale(t *testing.T, id int64, tok string) {
	t.Helper()
	if e.broken.calls == 0 {
		t.Fatal("revoke was not attempted")
	}
	if n, _ := e.rdb.Exists(context.Background(), fmt.Sprintf("auth:session:%d", id)).Result(); n != 1 {
		t.Fatal("test setup: the stale session should still be in Redis")
	}
	if _, err := e.auth.Verify(context.Background(), tok); apperror.From(err).Code != "SESSION_REVOKED" {
		t.Fatalf("stale token: %v, want SESSION_REVOKED", err)
	}
}

func TestRevocationHoldsWhenRedisDeleteFails(t *testing.T) {
	ctx := context.Background()

	t.Run("user roles replaced", func(t *testing.T) {
		e := setup(t)
		id := e.newUser(t, "sales@example.test")
		if _, err := e.users.ReplaceRoles(ctx, e.admin, id, []string{"sales"}); err != nil {
			t.Fatal(err)
		}
		tok := e.token(t, "sales@example.test")
		if _, err := e.users.ReplaceRoles(ctx, e.admin, id, []string{"viewer"}); err != nil {
			t.Fatalf("a failed Redis delete must not fail the committed change: %v", err)
		}
		e.wantStale(t, id, tok)
	})

	t.Run("role permissions replaced", func(t *testing.T) {
		e := setup(t)
		id := e.newUser(t, "viewer@example.test")
		if _, err := e.users.ReplaceRoles(ctx, e.admin, id, []string{"viewer"}); err != nil {
			t.Fatal(err)
		}
		tok := e.token(t, "viewer@example.test")
		var viewerRole int64
		e.db.Raw(`SELECT id FROM roles WHERE code = 'viewer'`).Scan(&viewerRole)
		if _, err := e.users.ReplaceRolePermissions(ctx, viewerRole, []string{"product.read"}); err != nil {
			t.Fatal(err)
		}
		e.wantStale(t, id, tok)
	})

	t.Run("user deactivated", func(t *testing.T) {
		e := setup(t)
		id := e.newUser(t, "x@example.test")
		tok := e.token(t, "x@example.test")
		if _, err := e.users.SetStatus(ctx, e.admin, id, false); err != nil {
			t.Fatal(err)
		}
		e.wantStale(t, id, tok)
	})
}

// Two admins demote each other at the same moment, many times over. Without the admin-role lock both
// transactions see the other admin still present and both commit, leaving no admin.
func TestLastAdminUnderConcurrency(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	other := e.newUser(t, "admin2@example.test")
	for i := range 25 {
		for _, id := range []int64{e.admin, other} {
			e.db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE code = 'admin' ON CONFLICT DO NOTHING`, id)
		}
		start := make(chan struct{})
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for j, pair := range [][2]int64{{e.admin, other}, {other, e.admin}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[j] = e.users.ReplaceRoles(ctx, pair[0], pair[1], []string{"viewer"})
			}()
		}
		close(start)
		wg.Wait()
		var admins int64
		e.db.Raw(`SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE r.code = 'admin'`).Scan(&admins)
		failed := 0
		for _, err := range errs {
			if apperror.From(err).Code == "LAST_ADMIN" {
				failed++
			} else if err != nil {
				t.Fatalf("round %d: unexpected error %v", i, err)
			}
		}
		if admins != 1 || failed != 1 {
			t.Fatalf("round %d: %d admins left, %d LAST_ADMIN errors; want 1 and 1", i, admins, failed)
		}
	}
}
