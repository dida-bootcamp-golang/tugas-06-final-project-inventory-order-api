// Package testutil provides a real PostgreSQL database for integration tests.
// Tests using it are built with the "integration" tag and need APP_TEST_POSTGRES_DSN.
package testutil

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"inventory-order-api/common/config"
	"inventory-order-api/migrations"
)

var (
	once    sync.Once
	shared  *gorm.DB
	initErr error
)

// DB returns a migrated test database with all data tables emptied.
// It refuses any database whose name does not end in "_test", so a misconfigured
// DSN can never reset the development database.
func DB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("APP_TEST_POSTGRES_DSN")
	if dsn == "" {
		SkipOrFail(t, "APP_TEST_POSTGRES_DSN not set; run `make test-integration`")
	}
	once.Do(func() {
		u, err := url.Parse(dsn)
		if err != nil || !strings.HasSuffix(strings.TrimPrefix(u.Path, "/"), "_test") {
			initErr = fmt.Errorf("refusing to use database %q: name must end with _test", u.Path)
			return
		}
		log := slog.New(slog.NewTextHandler(io.Discard, nil))
		shared, initErr = config.OpenPostgres(context.Background(), config.PostgresConfig{
			DSN: dsn, MaxOpenConns: 20, MaxIdleConns: 5,
		}, log)
		if initErr != nil {
			return
		}
		// Start from an empty schema every run (safe: the name check above guarantees a *_test database).
		if initErr = shared.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public").Error; initErr != nil {
			return
		}
		sqlDB, _ := shared.DB()
		initErr = migrations.Run(context.Background(), sqlDB, "up")
	})
	if initErr != nil {
		t.Fatal(initErr)
	}
	Truncate(t, shared)
	return shared
}

// Truncate empties business tables but keeps RBAC reference data from the migrations.
func Truncate(t *testing.T, db *gorm.DB) {
	t.Helper()
	err := db.Exec(`TRUNCATE stock_movements, order_status_histories, order_items, orders,
		products, categories, customers, user_roles, users RESTART IDENTITY CASCADE`).Error
	if err != nil {
		t.Fatal(err)
	}
}
