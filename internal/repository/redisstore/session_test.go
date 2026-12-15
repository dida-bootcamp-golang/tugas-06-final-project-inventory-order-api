package redisstore_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"inventory-order-api/common/config"
	"inventory-order-api/internal/repository/redisstore"
)

// A Redis that accepts connections but never answers (hung server, network partition):
// the call must return when the caller's context deadline passes, not after go-redis' own timeouts.
func TestDeleteRespectsContextDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = c.Close() })
		}
	}()

	rdb := redis.NewClient(config.RedisOptions(config.RedisConfig{Addr: ln.Addr().String()}))
	t.Cleanup(func() { _ = rdb.Close() })
	store := redisstore.NewSessionStore(rdb)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = store.DeleteIfJTI(ctx, 1, "jti")
	if err == nil {
		t.Fatal("expected an error from a silent server")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("returned after %v, the 200ms context deadline was not respected", d)
	}
}
