//go:build integration

package route_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"inventory-order-api/app/route"
	"inventory-order-api/common/config"
	"inventory-order-api/internal/testutil"
)

const testPassword = "test-only-Pass#1" // not a real credential

func authConfig(t *testing.T) config.Config {
	t.Helper()
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	return config.Config{
		HTTP: config.HTTPConfig{MaxBodyBytes: 1 << 20},
		Log:  config.LogConfig{Level: "info"},
		JWT: config.JWTConfig{
			Secret: base64.StdEncoding.EncodeToString(secret), Issuer: "inventory-order-api",
			Audience: "inventory-order-api", AccessTTL: 15 * time.Minute,
		},
		Auth: config.AuthConfig{BcryptCost: 4},
	}
}

type authServer struct {
	h    http.Handler
	db   *gorm.DB
	rdb  *redis.Client
	logs *bytes.Buffer
}

func newAuthServer(t *testing.T, cfg config.Config, db *gorm.DB, rdb *redis.Client) authServer {
	t.Helper()
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	auth, err := route.NewAuth(cfg, db, rdb, log)
	if err != nil {
		t.Fatal(err)
	}
	h := route.New(route.Dependency{Config: cfg, Logger: log, DB: db, Redis: rdb, Auth: auth, Verifier: auth})
	return authServer{h: h, db: db, rdb: rdb, logs: logs}
}

type loginData struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	User        struct {
		ID          int64    `json:"id"`
		Roles       []string `json:"roles"`
		Permissions []string `json:"permissions"`
	} `json:"user"`
}

func (s authServer) login(t *testing.T, email string) loginData {
	t.Helper()
	code, env := call(t, s.h, "POST", "/api/auth/v1/login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, email, testPassword))
	if code != 200 {
		t.Fatalf("login %s: %d %s", email, code, env.Meta.Code)
	}
	var d loginData
	if err := json.Unmarshal(env.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func (s authServer) register(t *testing.T, email string) {
	t.Helper()
	code, env := call(t, s.h, "POST", "/api/auth/v1/register", "", fmt.Sprintf(`{"name":"Test User","email":%q,"password":%q}`, email, testPassword))
	if code != 201 {
		t.Fatalf("register %s: %d %s", email, code, env.Meta.Code)
	}
}

func wantCode(t *testing.T, s authServer, method, path, token, body string, status int, code string) envelope {
	t.Helper()
	got, env := call(t, s.h, method, path, token, body)
	if got != status || env.Meta.Code != code {
		t.Fatalf("%s %s: got %d %s, want %d %s", method, path, got, env.Meta.Code, status, code)
	}
	return env
}

func TestAuthAPIRegisterAndLogin(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	reg := `{"name":"Test User","email":"Viewer@Example.TEST","password":"` + testPassword + `"}`

	env := wantCode(t, s, "POST", "/api/auth/v1/register", "", reg, 201, "SUCCESS")
	body := string(env.Data)
	if !strings.Contains(body, `"roles":["viewer"]`) || !strings.Contains(body, `"email":"viewer@example.test"`) {
		t.Errorf("register data = %s", body)
	}
	if strings.Contains(strings.ToLower(body), "password") || strings.Contains(body, "$2a$") {
		t.Errorf("register response leaks credential fields: %s", body)
	}
	wantCode(t, s, "POST", "/api/auth/v1/register", "", reg, 409, "EMAIL_TAKEN")
	wantCode(t, s, "POST", "/api/auth/v1/register", "",
		`{"name":"X","email":"x@example.test","password":"`+testPassword+`","roles":["admin"]}`, 400, "VALIDATION_ERROR")
	wantCode(t, s, "POST", "/api/auth/v1/register", "", `{"name":"X","email":"x@example.test","password":"short"}`, 400, "INVALID_PASSWORD")

	wrong := wantCode(t, s, "POST", "/api/auth/v1/login", "", `{"email":"viewer@example.test","password":"wrong-password"}`, 401, "INVALID_CREDENTIALS")
	unknown := wantCode(t, s, "POST", "/api/auth/v1/login", "", `{"email":"nobody@example.test","password":"wrong-password"}`, 401, "INVALID_CREDENTIALS")
	if wrong.Meta.Message != unknown.Meta.Message {
		t.Errorf("unknown email and wrong password must look identical: %q vs %q", wrong.Meta.Message, unknown.Meta.Message)
	}

	d := s.login(t, " VIEWER@example.test ")
	if d.TokenType != "Bearer" || d.AccessToken == "" || d.ExpiresIn < 890 || d.ExpiresIn > 900 {
		t.Errorf("login data = %+v", d)
	}
	ttl, err := s.rdb.PTTL(context.Background(), fmt.Sprintf("auth:session:%d", d.User.ID)).Result()
	if err != nil || ttl < 14*time.Minute || ttl > 15*time.Minute {
		t.Errorf("session TTL = %v (%v), want about 15m", ttl, err)
	}

	me := wantCode(t, s, "GET", "/api/auth/v1/me", d.AccessToken, "", 200, "SUCCESS")
	if !strings.Contains(string(me.Data), `"email":"viewer@example.test"`) {
		t.Errorf("me = %s", me.Data)
	}
	wantCode(t, s, "GET", "/api/auth/v1/me", "", "", 401, "UNAUTHORIZED")
	wantCode(t, s, "GET", "/api/auth/v1/me", d.AccessToken+"x", "", 401, "UNAUTHORIZED")

	// Default viewer role: category.read only.
	wantCode(t, s, "GET", "/api/master/v1/categories", d.AccessToken, "", 200, "SUCCESS")
	wantCode(t, s, "POST", "/api/master/v1/categories", d.AccessToken, `{"name":"Nope"}`, 403, "FORBIDDEN")

	logs := s.logs.String()
	for _, secret := range []string{testPassword, "wrong-password", d.AccessToken, strings.Split(d.AccessToken, ".")[2]} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain a secret value (%d chars)", len(secret))
		}
	}
}

func TestAuthAPISessionLifecycle(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	s.register(t, "a@example.test")

	first := s.login(t, "a@example.test")
	second := s.login(t, "a@example.test")
	wantCode(t, s, "GET", "/api/auth/v1/me", first.AccessToken, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "GET", "/api/auth/v1/me", second.AccessToken, "", 200, "SUCCESS")

	// An old token cannot log out the newer session (R2).
	wantCode(t, s, "POST", "/api/auth/v1/logout", first.AccessToken, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "GET", "/api/auth/v1/me", second.AccessToken, "", 200, "SUCCESS")

	// Role change bumps security_version in the same transaction: the live session dies at once.
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE code = 'warehouse'`, second.User.ID).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE users SET security_version = security_version + 1 WHERE id = ?`, second.User.ID).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCode(t, s, "GET", "/api/auth/v1/me", second.AccessToken, "", 401, "SESSION_REVOKED")
	third := s.login(t, "a@example.test")
	if !strings.Contains(strings.Join(third.User.Roles, ","), "warehouse") {
		t.Errorf("roles after re-login = %v", third.User.Roles)
	}

	// Disabled account: session rejected, new login refused.
	if err := s.db.Exec(`UPDATE users SET is_active = false, security_version = security_version + 1 WHERE id = ?`, third.User.ID).Error; err != nil {
		t.Fatal(err)
	}
	wantCode(t, s, "GET", "/api/auth/v1/me", third.AccessToken, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "POST", "/api/auth/v1/login", "", `{"email":"a@example.test","password":"`+testPassword+`"}`, 403, "ACCOUNT_DISABLED")
	if err := s.db.Exec(`UPDATE users SET is_active = true WHERE id = ?`, third.User.ID).Error; err != nil {
		t.Fatal(err)
	}

	fourth := s.login(t, "a@example.test")
	wantCode(t, s, "POST", "/api/auth/v1/logout", fourth.AccessToken, "", 200, "SUCCESS")
	wantCode(t, s, "GET", "/api/auth/v1/me", fourth.AccessToken, "", 401, "SESSION_REVOKED")
	if n, _ := s.rdb.Exists(context.Background(), fmt.Sprintf("auth:session:%d", fourth.User.ID)).Result(); n != 0 {
		t.Error("session key still present after logout")
	}
}

// Infrastructure failures fail closed with 503, never as an anonymous or authenticated pass.
func TestAuthAPIFailsClosed(t *testing.T) {
	cfg := authConfig(t)
	db := testutil.DB(t)
	healthy := newAuthServer(t, cfg, db, testutil.Redis(t))
	healthy.register(t, "a@example.test")
	token := healthy.login(t, "a@example.test").AccessToken

	deadRedis := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = deadRedis.Close() })
	noRedis := newAuthServer(t, cfg, db, deadRedis)
	wantCode(t, noRedis, "GET", "/api/auth/v1/me", token, "", 503, "SERVICE_UNAVAILABLE")
	wantCode(t, noRedis, "GET", "/api/master/v1/categories", token, "", 503, "SERVICE_UNAVAILABLE")
	wantCode(t, noRedis, "POST", "/api/auth/v1/login", "", `{"email":"a@example.test","password":"`+testPassword+`"}`, 503, "SERVICE_UNAVAILABLE")
	wantCode(t, noRedis, "GET", "/readyz", "", "", 503, "SERVICE_UNAVAILABLE")

	closedDB, err := gorm.Open(postgres.Open(os.Getenv("APP_TEST_POSTGRES_DSN")), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := closedDB.DB()
	_ = sqlDB.Close()
	noDB := newAuthServer(t, cfg, closedDB, healthy.rdb)
	wantCode(t, noDB, "GET", "/api/auth/v1/me", token, "", 503, "SERVICE_UNAVAILABLE")
	wantCode(t, noDB, "GET", "/api/master/v1/categories", token, "", 503, "SERVICE_UNAVAILABLE")

	// Recovery: the same token works again once both are reachable.
	wantCode(t, healthy, "GET", "/api/auth/v1/me", token, "", 200, "SUCCESS")
}

func mustJSON(t *testing.T, raw []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}
