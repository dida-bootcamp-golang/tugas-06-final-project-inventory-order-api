package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

type fakeVerifier struct {
	principal entity.Principal
	err       error
	gotToken  string
}

func (f *fakeVerifier) Verify(_ context.Context, token string) (entity.Principal, error) {
	f.gotToken = token
	return f.principal, f.err
}

func newEngine(v SessionVerifier, perms ...string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", Authenticate(v), RequirePermission(perms...), func(c *gin.Context) {
		p, _ := CurrentPrincipal(c)
		c.JSON(200, gin.H{"user_id": p.UserID})
	})
	return r
}

func do(r http.Handler, auth string) (int, string) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var body struct {
		Meta struct{ Code string } `json:"meta"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body.Meta.Code
}

// Regression for boilerplate issue B2: short or malformed headers must be 401, never a panic.
func TestMalformedAuthorizationHeaders(t *testing.T) {
	v := &fakeVerifier{principal: entity.Principal{UserID: 1}}
	r := newEngine(v)
	for _, h := range []string{"", "B", "Bearer", "Bearer ", "Bearer    ", "Basic abc", "Token abc", "Bearer a b", "bearerabc"} {
		if code, _ := do(r, h); code != http.StatusUnauthorized {
			t.Errorf("header %q: status %d, want 401", h, code)
		}
	}
	if v.gotToken != "" {
		t.Errorf("verifier must not be called for malformed headers, got %q", v.gotToken)
	}
}

func TestBearerSchemeIsCaseInsensitive(t *testing.T) {
	v := &fakeVerifier{principal: entity.Principal{UserID: 7}}
	if code, _ := do(newEngine(v), "bearer tok.en.value"); code != 200 || v.gotToken != "tok.en.value" {
		t.Fatalf("code=%d token=%q", code, v.gotToken)
	}
}

func TestVerifierErrorsFailClosed(t *testing.T) {
	cases := []struct {
		err  error
		code int
	}{
		{apperror.Unauthorized("session revoked"), 401},
		{apperror.Unavailable(errors.New("redis down")), 503},
		{errors.New("unexpected"), 500},
	}
	for _, tc := range cases {
		v := &fakeVerifier{principal: entity.Principal{UserID: 1, Permissions: []string{"a"}}, err: tc.err}
		if code, _ := do(newEngine(v, "a"), "Bearer t"); code != tc.code {
			t.Errorf("err %v: status %d, want %d", tc.err, code, tc.code)
		}
	}
}

func TestRequirePermission(t *testing.T) {
	v := &fakeVerifier{principal: entity.Principal{UserID: 1, Permissions: []string{"category.read"}}}
	if code, _ := do(newEngine(v, "category.read"), "Bearer t"); code != 200 {
		t.Errorf("has permission: %d", code)
	}
	if code, meta := do(newEngine(v, "category.write"), "Bearer t"); code != 403 || meta != apperror.CodeForbidden {
		t.Errorf("missing permission: %d %s", code, meta)
	}
	if code, _ := do(newEngine(v, "category.read", "category.write"), "Bearer t"); code != 403 {
		t.Errorf("requires all permissions: %d", code)
	}
}

func TestNotConfiguredVerifierIs503(t *testing.T) {
	if code, meta := do(newEngine(NotConfiguredVerifier{}), "Bearer t"); code != 503 || meta != apperror.CodeUnavailable {
		t.Fatalf("got %d %s", code, meta)
	}
}
