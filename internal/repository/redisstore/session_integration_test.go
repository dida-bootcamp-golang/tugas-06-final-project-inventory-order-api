//go:build integration

package redisstore_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"inventory-order-api/internal/entity"
	"inventory-order-api/internal/repository/redisstore"
	"inventory-order-api/internal/testutil"
)

const userKey = "auth:session:7"

func session(jti string, version int64) entity.Session {
	now := time.Now().UTC().Truncate(time.Second)
	return entity.Session{
		UserID: 7, JTI: jti, Token: entity.Secret("header.payload-" + jti + ".sig"),
		SecurityVersion: version, Roles: []string{"sales", "viewer"},
		Permissions: []string{"category.read", "order.create"},
		IssuedAt:    now, ExpiresAt: now.Add(15 * time.Minute),
	}
}

func TestSaveAndGetRoundTrip(t *testing.T) {
	rdb := testutil.Redis(t)
	s := redisstore.NewSessionStore(rdb)
	ctx := context.Background()
	in := session("jti-1", 3)

	saved, err := s.SaveIfNotOlder(ctx, in, 15*time.Minute)
	if err != nil || !saved {
		t.Fatalf("save = %v, %v", saved, err)
	}
	if rdb.Exists(ctx, userKey).Val() != 1 {
		t.Fatalf("key %s not written", userKey)
	}
	ttl := rdb.PTTL(ctx, userKey).Val()
	if ttl <= 14*time.Minute+58*time.Second || ttl > 15*time.Minute {
		t.Errorf("pttl = %v, want about 15m", ttl)
	}

	out, err := s.Get(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if out.UserID != 7 || out.JTI != in.JTI || out.Token.Reveal() != in.Token.Reveal() || out.SecurityVersion != 3 ||
		!slices.Equal(out.Roles, in.Roles) || !slices.Equal(out.Permissions, in.Permissions) ||
		!out.IssuedAt.Equal(in.IssuedAt) || !out.ExpiresAt.Equal(in.ExpiresAt) {
		t.Errorf("round trip mismatch:\n in  %+v\n out %+v", in, out)
	}
}

func TestGetMissingAndCorrupt(t *testing.T) {
	rdb := testutil.Redis(t)
	s := redisstore.NewSessionStore(rdb)
	ctx := context.Background()

	if _, err := s.Get(ctx, 7); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	for _, bad := range []string{"not json", `{"jti":"","token":"t","security_version":1}`, `{"jti":"x","token":"t"}`, `[]`} {
		rdb.Set(ctx, userKey, bad, time.Minute)
		_, err := s.Get(ctx, 7)
		if !errors.Is(err, redisstore.ErrSessionCorrupt) {
			t.Errorf("%q: err = %v, want ErrSessionCorrupt", bad, err)
		}
		// A corrupt value must not block a fresh login.
		if saved, err := s.SaveIfNotOlder(ctx, session("fresh", 1), time.Minute); err != nil || !saved {
			t.Errorf("%q: save over corrupt = %v, %v", bad, saved, err)
		}
	}
}

// R5: an older security version never overwrites a newer session; equal versions replace (R1).
func TestSaveIfNotOlder(t *testing.T) {
	s := redisstore.NewSessionStore(testutil.Redis(t))
	ctx := context.Background()

	mustSave := func(sess entity.Session, want bool) {
		t.Helper()
		saved, err := s.SaveIfNotOlder(ctx, sess, time.Minute)
		if err != nil || saved != want {
			t.Fatalf("save %s v%d = %v, %v; want %v", sess.JTI, sess.SecurityVersion, saved, err, want)
		}
	}
	mustSave(session("new", 2), true)
	mustSave(session("stale", 1), false)
	if got, _ := s.Get(ctx, 7); got.JTI != "new" {
		t.Fatalf("stale login overwrote the newer session: %s", got.JTI)
	}
	mustSave(session("replacement", 2), true)
	if got, _ := s.Get(ctx, 7); got.JTI != "replacement" {
		t.Fatalf("same version must replace: %s", got.JTI)
	}
	mustSave(session("upgraded", 3), true)
}

// R2/R8: only the owner of the session (same jti) can delete it.
func TestDeleteIfJTI(t *testing.T) {
	rdb := testutil.Redis(t)
	s := redisstore.NewSessionStore(rdb)
	ctx := context.Background()
	s.SaveIfNotOlder(ctx, session("current", 1), time.Minute)

	if deleted, err := s.DeleteIfJTI(ctx, 7, "old"); err != nil || deleted {
		t.Fatalf("old jti deleted the session: %v %v", deleted, err)
	}
	if rdb.Exists(ctx, userKey).Val() != 1 {
		t.Fatal("session gone after delete with wrong jti")
	}
	if deleted, err := s.DeleteIfJTI(ctx, 7, "current"); err != nil || !deleted {
		t.Fatalf("owner delete = %v %v", deleted, err)
	}
	if deleted, _ := s.DeleteIfJTI(ctx, 7, "current"); deleted {
		t.Error("second delete reported success")
	}
	rdb.Set(ctx, userKey, "garbage", time.Minute)
	if deleted, err := s.DeleteIfJTI(ctx, 7, "current"); err != nil || deleted {
		t.Errorf("corrupt value: %v %v", deleted, err)
	}
}

// R3: concurrent writes leave exactly one complete session, never a mixed or broken value.
func TestConcurrentSaves(t *testing.T) {
	s := redisstore.NewSessionStore(testutil.Redis(t))
	ctx := context.Background()
	var wg sync.WaitGroup
	jtis := make([]string, 20)
	for i := range jtis {
		jtis[i] = fmt.Sprintf("jti-%02d", i)
		wg.Add(1)
		go func(jti string) {
			defer wg.Done()
			if _, err := s.SaveIfNotOlder(ctx, session(jti, 1), time.Minute); err != nil {
				t.Error(err)
			}
		}(jtis[i])
	}
	wg.Wait()
	got, err := s.Get(ctx, 7)
	if err != nil || !slices.Contains(jtis, got.JTI) || !strings.Contains(got.Token.Reveal(), got.JTI) {
		t.Fatalf("final session = %+v, %v", got, err)
	}
}

func TestSaveRejectsInvalidInput(t *testing.T) {
	rdb := testutil.Redis(t)
	s := redisstore.NewSessionStore(rdb)
	ctx := context.Background()
	noJTI := session("", 1)
	noToken := session("x", 1)
	noToken.Token = ""
	for name, tc := range map[string]struct {
		sess entity.Session
		ttl  time.Duration
	}{
		"zero ttl":     {session("x", 1), 0},
		"negative ttl": {session("x", 1), -time.Second},
		"sub-ms ttl":   {session("x", 1), time.Microsecond},
		"no jti":       {noJTI, time.Minute},
		"no token":     {noToken, time.Minute},
		"version 0":    {session("x", 0), time.Minute},
	} {
		if _, err := s.SaveIfNotOlder(ctx, tc.sess, tc.ttl); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if rdb.Exists(ctx, userKey).Val() != 0 {
		t.Error("invalid input wrote a key")
	}
}

// Redis unavailable: errors are returned (never ErrNotFound, which would mean "logged out")
// and do not contain the token.
func TestRedisUnavailable(t *testing.T) {
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = down.Close() })
	s := redisstore.NewSessionStore(down)
	ctx := context.Background()
	in := session("jti-down", 1)

	_, saveErr := s.SaveIfNotOlder(ctx, in, time.Minute)
	_, getErr := s.Get(ctx, 7)
	_, delErr := s.DeleteIfJTI(ctx, 7, "jti-down")
	for name, err := range map[string]error{"save": saveErr, "get": getErr, "delete": delErr} {
		if err == nil || errors.Is(err, entity.ErrNotFound) {
			t.Errorf("%s: err = %v, want infrastructure error", name, err)
			continue
		}
		if strings.Contains(err.Error(), in.Token.Reveal()) || strings.Contains(err.Error(), "payload-") {
			t.Errorf("%s error leaks the token: %v", name, err)
		}
	}
}
