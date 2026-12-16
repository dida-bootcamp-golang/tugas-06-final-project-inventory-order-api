package testutil

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/redis/go-redis/v9"
)

// Redis returns a client on a dedicated test database with all auth:* keys removed.
// Needs APP_TEST_REDIS_ADDR, APP_TEST_REDIS_PASSWORD and APP_TEST_REDIS_DB (must not be 0,
// which is the development database). Only keys with the auth: prefix are deleted; there is no FLUSHDB.
func Redis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("APP_TEST_REDIS_ADDR")
	if addr == "" {
		SkipOrFail(t, "APP_TEST_REDIS_ADDR not set; run `make test-integration`")
	}
	db, err := strconv.Atoi(os.Getenv("APP_TEST_REDIS_DB"))
	if err != nil || db < 1 || db > 15 {
		t.Fatalf("APP_TEST_REDIS_DB must be 1..15 (0 is the development database), got %q", os.Getenv("APP_TEST_REDIS_DB"))
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("APP_TEST_REDIS_PASSWORD"), DB: db})
	t.Cleanup(func() { _ = rdb.Close() })

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis ping: %v", err)
	}
	iter := rdb.Scan(ctx, 0, "auth:*", 100).Iterator()
	for iter.Next(ctx) {
		if err := rdb.Del(ctx, iter.Val()).Err(); err != nil {
			t.Fatal(err)
		}
	}
	if err := iter.Err(); err != nil {
		t.Fatal(err)
	}
	return rdb
}
