package security

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	secret = []byte("0123456789abcdef0123456789abcdef") // 32 bytes, test only
	t0     = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
)

func newManager(t *testing.T, now time.Time) *TokenManager {
	t.Helper()
	m, err := NewTokenManager(secret, "inventory-order-api", "inventory-order-api", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return now }
	return m
}

// valid returns claims that pass every check; tests mutate one field at a time.
func valid() jwt.RegisteredClaims {
	return jwt.RegisteredClaims{
		Subject:   "42",
		ID:        "0193f1a2-0000-7000-8000-000000000001",
		Issuer:    "inventory-order-api",
		Audience:  jwt.ClaimStrings{"inventory-order-api"},
		IssuedAt:  jwt.NewNumericDate(t0),
		NotBefore: jwt.NewNumericDate(t0),
		ExpiresAt: jwt.NewNumericDate(t0.Add(15 * time.Minute)),
	}
}

func sign(t *testing.T, method jwt.SigningMethod, key any, c jwt.Claims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, c).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestIssueAndParseRoundTrip(t *testing.T) {
	m := newManager(t, t0.Add(123*time.Millisecond))
	token, issued, err := m.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if issued.JTI == "" || issued.ExpiresAt.Sub(issued.IssuedAt) != 15*time.Minute {
		t.Fatalf("issued claims = %+v", issued)
	}
	parsed, err := m.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.UserID != 42 || parsed.JTI != issued.JTI ||
		!parsed.IssuedAt.Equal(issued.IssuedAt) || !parsed.ExpiresAt.Equal(issued.ExpiresAt) {
		t.Errorf("parsed %+v != issued %+v", parsed, issued)
	}

	_, second, _ := m.Issue(42)
	if second.JTI == issued.JTI {
		t.Error("every token needs a unique jti")
	}
}

func TestParseRejects(t *testing.T) {
	m := newManager(t, t0.Add(time.Minute))
	otherSecret := []byte("ffffffffffffffffffffffffffffffff")
	mutate := func(f func(*jwt.RegisteredClaims)) jwt.RegisteredClaims { c := valid(); f(&c); return c }
	good := sign(t, jwt.SigningMethodHS256, secret, valid())

	cases := map[string]string{
		"alg none":          sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid()),
		"alg HS512":         sign(t, jwt.SigningMethodHS512, secret, valid()),
		"wrong secret":      sign(t, jwt.SigningMethodHS256, otherSecret, valid()),
		"wrong issuer":      sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.Issuer = "evil" })),
		"wrong audience":    sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"other"} })),
		"no audience":       sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.Audience = nil })),
		"no exp":            sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil })),
		"no iat":            sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.IssuedAt = nil })),
		"nbf in future":     sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.NotBefore = jwt.NewNumericDate(t0.Add(time.Hour)) })),
		"iat in future":     sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.IssuedAt = jwt.NewNumericDate(t0.Add(time.Hour)) })),
		"sub not a number":  sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.Subject = "abc" })),
		"sub zero":          sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.Subject = "0" })),
		"sub negative":      sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.Subject = "-1" })),
		"sub empty":         sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.Subject = "" })),
		"jti empty":         sign(t, jwt.SigningMethodHS256, secret, mutate(func(c *jwt.RegisteredClaims) { c.ID = "" })),
		"empty string":      "",
		"garbage":           "not.a.jwt",
		"tampered payload":  tamper(good),
		"signature removed": good[:strings.LastIndex(good, ".")+1],
	}
	for name, token := range cases {
		if _, err := m.Parse(token); !errors.Is(err, ErrTokenInvalid) {
			t.Errorf("%s: err = %v, want ErrTokenInvalid", name, err)
		}
	}
}

func TestParseExpiry(t *testing.T) {
	token := sign(t, jwt.SigningMethodHS256, secret, valid()) // exp = t0 + 15m

	if _, err := newManager(t, t0.Add(15*time.Minute+2*time.Second)).Parse(token); err != nil {
		t.Errorf("within %v leeway: %v", clockLeeway, err)
	}
	if _, err := newManager(t, t0.Add(16*time.Minute)).Parse(token); !errors.Is(err, ErrTokenExpired) {
		t.Errorf("expired: err = %v, want ErrTokenExpired", err)
	}
}

func TestNewTokenManagerValidates(t *testing.T) {
	if _, err := NewTokenManager([]byte("short"), "i", "a", time.Minute); err == nil {
		t.Error("short secret accepted")
	}
	if _, err := NewTokenManager(secret, "", "a", time.Minute); err == nil {
		t.Error("empty issuer accepted")
	}
	if _, err := NewTokenManager(secret, "i", "a", 0); err == nil {
		t.Error("zero ttl accepted")
	}
	m := newManager(t, t0)
	if _, _, err := m.Issue(0); err == nil {
		t.Error("user id 0 accepted")
	}
}

// tamper flips one character in the payload while keeping the original signature.
func tamper(token string) string {
	parts := strings.Split(token, ".")
	p := []byte(parts[1])
	if p[5] == 'A' {
		p[5] = 'B'
	} else {
		p[5] = 'A'
	}
	parts[1] = string(p)
	return strings.Join(parts, ".")
}
