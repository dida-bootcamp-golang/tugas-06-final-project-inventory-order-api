package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 32 random bytes, base64. Test-only value.
const testSecret = "q7d0mI0bq0b7Y3bdlE8m2Ck1x8m0b2kZ0n8a1c3P5vE="

func setRequiredEnv(t *testing.T) {
	t.Setenv("APP_CONFIG_FILE", "")
	t.Setenv("APP_POSTGRES_DSN", "postgres://u:p@localhost:5432/db?sslmode=disable")
	t.Setenv("APP_REDIS_ADDR", "localhost:6379")
	t.Setenv("APP_JWT_SECRET", testSecret)
}

func writeJSON(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadDefaults(t *testing.T) {
	setRequiredEnv(t)
	t.Chdir(t.TempDir()) // no environment/config.json here

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.App.Port != 8090 || cfg.App.Env != EnvDevelopment {
		t.Errorf("app defaults = %+v", cfg.App)
	}
	if cfg.JWT.AccessTTL != 15*time.Minute {
		t.Errorf("access_ttl = %v", cfg.JWT.AccessTTL)
	}
	if cfg.Auth.BcryptCost != 12 || cfg.HTTP.MaxBodyBytes != 1<<20 {
		t.Errorf("defaults not applied: %+v %+v", cfg.Auth, cfg.HTTP)
	}
}

func TestLoadJSONOverridesDefaults(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("APP_POSTGRES_DSN", "")
	path := writeJSON(t, `{
		"app": {"port": 9000},
		"postgres": {"dsn": "postgres://json"},
		"jwt": {"access_ttl": "30m"}
	}`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.App.Port != 9000 || cfg.JWT.AccessTTL != 30*time.Minute {
		t.Errorf("json not applied: port=%d ttl=%v", cfg.App.Port, cfg.JWT.AccessTTL)
	}
}

func TestEnvOverridesJSON(t *testing.T) {
	setRequiredEnv(t)
	path := writeJSON(t, `{"app": {"port": 9000, "env": "development"}, "redis": {"addr": "json:6379", "db": 1}}`)
	t.Setenv("APP_APP_PORT", "9100")
	t.Setenv("APP_REDIS_ADDR", "env:6379")
	t.Setenv("APP_REDIS_DB", "3")
	t.Setenv("APP_HTTP_SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("APP_POSTGRES_LOG_SQL", "true")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.App.Port != 9100 {
		t.Errorf("port = %d, want env 9100", cfg.App.Port)
	}
	if cfg.Redis.Addr != "env:6379" || cfg.Redis.DB != 3 {
		t.Errorf("redis = %+v", cfg.Redis)
	}
	if cfg.HTTP.ShutdownTimeout != 3*time.Second || !cfg.Postgres.LogSQL {
		t.Errorf("typed env overrides failed: %v %v", cfg.HTTP.ShutdownTimeout, cfg.Postgres.LogSQL)
	}
}

func TestMissingRequiredValues(t *testing.T) {
	t.Setenv("APP_CONFIG_FILE", "")
	t.Setenv("APP_POSTGRES_DSN", "")
	t.Setenv("APP_REDIS_ADDR", "")
	t.Setenv("APP_JWT_SECRET", "")
	t.Chdir(t.TempDir())

	_, err := Load("")
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"postgres.dsn", "redis.addr", "jwt.secret"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestInvalidValues(t *testing.T) {
	cases := map[string]struct{ key, val, want string }{
		"secret not base64": {"APP_JWT_SECRET", "not base64!!", "base64"},
		"secret too short":  {"APP_JWT_SECRET", "c2hvcnQ=", "at least 32 bytes"},
		"bad env":           {"APP_APP_ENV", "staging", "app.env"},
		"bad port":          {"APP_APP_PORT", "70000", "app.port"},
		"ttl too long":      {"APP_JWT_ACCESS_TTL", "48h", "access_ttl"},
		"bad bcrypt cost":   {"APP_AUTH_BCRYPT_COST", "4", "bcrypt_cost"},
		"bad log level":     {"APP_LOG_LEVEL", "trace", "log.level"},
		"bad duration":      {"APP_JWT_ACCESS_TTL", "fifteen", "decode config"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			setRequiredEnv(t)
			t.Chdir(t.TempDir())
			t.Setenv(tc.key, tc.val)
			_, err := Load("")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want mention of %q", err, tc.want)
			}
		})
	}
}

func TestExplicitMissingFileFails(t *testing.T) {
	setRequiredEnv(t)
	if _, err := Load(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("expected error for explicit missing file")
	}
}

func TestMalformedJSONFails(t *testing.T) {
	setRequiredEnv(t)
	if _, err := Load(writeJSON(t, `{"app": `)); err == nil {
		t.Fatal("expected error for malformed json")
	}
}

func TestExampleConfigIsValidShape(t *testing.T) {
	// The committed example must parse; its placeholder secret must be rejected so nobody runs with it.
	setRequiredEnv(t)
	t.Setenv("APP_JWT_SECRET", "")
	_, err := Load("../../environment/config.example.json")
	if err == nil || !strings.Contains(err.Error(), "jwt.secret") {
		t.Fatalf("example config should fail only on jwt.secret, got %v", err)
	}
}
