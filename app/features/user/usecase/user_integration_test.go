//go:build integration

package usecase_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	auth "inventory-order-api/app/features/auth/usecase"
	"inventory-order-api/app/features/user/usecase"
	"inventory-order-api/common/apperror"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/repository/redisstore"
	"inventory-order-api/internal/security"
	"inventory-order-api/internal/testutil"
)

type brokenSessions struct{ calls int }

func (b *brokenSessions) Revoke(context.Context, ...int64) error {
	b.calls++
	return errors.New("redis: connection refused")
}

// If deleting the Redis session fails after the role change committed, the old token is still rejected:
// Verify compares the session's security_version with the bumped one in PostgreSQL.
func TestRevocationHoldsWhenRedisDeleteFails(t *testing.T) {
	db, rdb := testutil.DB(t), testutil.Redis(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hasher, _ := security.NewPasswordHasher(4)
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	tokens, _ := security.NewTokenManager(secret, "test", "test", 15*time.Minute)
	users := repo.NewUserRepository(db)
	authUC := auth.New(users, redisstore.NewSessionStore(rdb), hasher, tokens, log)
	broken := &brokenSessions{}
	userUC := usecase.New(users, broken, hasher, repo.NewTxManager(db), log)
	ctx := context.Background()

	admin, err := authUC.Register(ctx, auth.RegisterInput{Name: "Admin", Email: "admin@example.test", Password: "test-only-Pass#1"})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE code = 'admin'`, admin.ID)
	u, _ := authUC.Register(ctx, auth.RegisterInput{Name: "Sales", Email: "sales@example.test", Password: "test-only-Pass#1"})
	if _, err := userUC.ReplaceRoles(ctx, admin.ID, u.ID, []string{"sales"}); err != nil {
		t.Fatal(err)
	}
	res, err := authUC.Login(ctx, auth.LoginInput{Email: "sales@example.test", Password: "test-only-Pass#1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authUC.Verify(ctx, res.AccessToken.Reveal()); err != nil {
		t.Fatal(err)
	}

	if _, err := userUC.ReplaceRoles(ctx, admin.ID, u.ID, []string{"viewer"}); err != nil {
		t.Fatalf("a failed Redis delete must not fail the committed role change: %v", err)
	}
	if broken.calls == 0 {
		t.Fatal("revoke was not attempted")
	}
	if n, _ := rdb.Exists(ctx, "auth:session:"+itoa(u.ID)).Result(); n != 1 {
		t.Fatal("test setup: the stale session should still be in Redis")
	}
	_, err = authUC.Verify(ctx, res.AccessToken.Reveal())
	if apperror.From(err).Code != "SESSION_REVOKED" {
		t.Fatalf("stale token: %v, want SESSION_REVOKED", err)
	}
}

func itoa(n int64) string { return fmt.Sprint(n) }
