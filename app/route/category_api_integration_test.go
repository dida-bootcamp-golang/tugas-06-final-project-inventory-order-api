//go:build integration

package route_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inventory-order-api/app/route"
	"inventory-order-api/common/config"
	"inventory-order-api/internal/entity"
	"inventory-order-api/internal/testutil"
)

// tokenVerifier maps fixed test tokens to principals. The real verifier is built in the auth feature.
type tokenVerifier map[string]entity.Principal

func (v tokenVerifier) Verify(_ context.Context, token string) (entity.Principal, error) {
	if p, ok := v[token]; ok {
		return p, nil
	}
	return entity.Principal{}, errUnauthorized
}

var errUnauthorized = &unauth{}

type unauth struct{}

func (*unauth) Error() string { return "unauthorized" }

type envelope struct {
	Meta struct {
		LogCode string `json:"log_code"`
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   *struct {
			Code    string `json:"code"`
			Details []struct{ Field, Message string }
		} `json:"error"`
	} `json:"meta"`
	Data json.RawMessage `json:"data"`
}

func newServer(t *testing.T) http.Handler {
	db := testutil.DB(t)
	return route.New(route.Dependency{
		Config: config.Config{HTTP: config.HTTPConfig{MaxBodyBytes: 1 << 20}, Log: config.LogConfig{Level: "info"}},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:     db,
		Verifier: tokenVerifier{
			"writer": {UserID: 1, Permissions: []string{"category.read", "category.write", "product.read", "product.write"}},
			"reader": {UserID: 2, Permissions: []string{"category.read", "product.read"}},
			"none":   {UserID: 3},
		},
	})
}

func call(t *testing.T, h http.Handler, method, path, token, body string) (int, envelope) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, r)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var env envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s: response is not the JSON envelope: %s", method, path, w.Body.String())
	}
	if env.Meta.LogCode == "" || w.Header().Get("X-Request-ID") != env.Meta.LogCode {
		t.Errorf("%s %s: log_code must equal X-Request-ID", method, path)
	}
	return w.Code, env
}

func TestCategoryAPIFlow(t *testing.T) {
	h := newServer(t)
	const base = "/api/master/v1/categories"

	code, env := call(t, h, "POST", base, "writer", `{"name":"  Alat   Tulis ","description":"pulpen"}`)
	if code != 201 || env.Meta.Error != nil {
		t.Fatalf("create: %d %+v", code, env.Meta)
	}
	var created struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	_ = json.Unmarshal(env.Data, &created)
	if created.Name != "Alat Tulis" {
		t.Errorf("name not normalized: %q", created.Name)
	}

	code, env = call(t, h, "POST", base, "writer", `{"name":"alat tulis"}`)
	if code != 409 || env.Meta.Code != "CATEGORY_NAME_TAKEN" {
		t.Errorf("duplicate: %d %s", code, env.Meta.Code)
	}

	code, env = call(t, h, "GET", base+"?search=tulis&sort_by=name&sort_order=asc&page=1&limit=5", "reader", "")
	var list struct {
		Items      []json.RawMessage `json:"items"`
		Pagination struct {
			TotalData   int64 `json:"total_data"`
			Limit       int   `json:"limit"`
			TotalPages  int64 `json:"total_pages"`
			CurrentPage int   `json:"current_page"`
		} `json:"pagination"`
	}
	_ = json.Unmarshal(env.Data, &list)
	if code != 200 || len(list.Items) != 1 || list.Pagination.TotalData != 1 || list.Pagination.TotalPages != 1 || list.Pagination.Limit != 5 {
		t.Errorf("list: %d %+v", code, list.Pagination)
	}

	code, _ = call(t, h, "PUT", base+"/1", "writer", `{"name":"ATK"}`)
	if code != 200 {
		t.Errorf("update: %d", code)
	}
	code, env = call(t, h, "GET", base+"/999", "reader", "")
	if code != 404 || env.Meta.Code != "CATEGORY_NOT_FOUND" {
		t.Errorf("missing: %d %s", code, env.Meta.Code)
	}
	code, _ = call(t, h, "DELETE", base+"/1", "writer", "")
	if code != 200 {
		t.Errorf("delete: %d", code)
	}
}

func TestCategoryAPIRejectsBadInput(t *testing.T) {
	h := newServer(t)
	const base = "/api/master/v1/categories"
	cases := []struct {
		method, path, token, body string
		status                    int
		code, field               string
	}{
		{"GET", base, "", "", 401, "UNAUTHORIZED", ""},
		{"GET", base, "nope", "", 500, "INTERNAL_ERROR", ""}, // verifier returned a non-apperror: fails closed
		{"GET", base, "none", "", 403, "FORBIDDEN", ""},
		{"POST", base, "reader", `{"name":"x"}`, 403, "FORBIDDEN", ""},
		{"GET", base + "/abc", "reader", "", 400, "VALIDATION_ERROR", "id"},
		{"GET", base + "/0", "reader", "", 400, "VALIDATION_ERROR", "id"},
		{"GET", base + "?sort_by=password", "reader", "", 400, "INVALID_QUERY_PARAMETER", "sort_by"},
		{"GET", base + "?sort_order=up", "reader", "", 400, "INVALID_QUERY_PARAMETER", "sort_order"},
		{"GET", base + "?limit=1000", "reader", "", 400, "INVALID_QUERY_PARAMETER", "limit"},
		{"GET", base + "?page=-1", "reader", "", 400, "INVALID_QUERY_PARAMETER", "page"},
		{"POST", base, "writer", `{"name":"   "}`, 400, "VALIDATION_ERROR", "name"},
		{"POST", base, "writer", `{"name":"x","id":99}`, 400, "VALIDATION_ERROR", "id"},
		{"POST", base, "writer", `{"name":` + `"` + strings.Repeat("a", 101) + `"}`, 400, "VALIDATION_ERROR", "name"},
		{"POST", base, "writer", `not json`, 400, "VALIDATION_ERROR", ""},
		{"POST", base, "writer", ``, 400, "VALIDATION_ERROR", ""},
		{"PATCH", base, "writer", ``, 405, "METHOD_NOT_ALLOWED", ""},
		{"GET", "/api/master/v1/nope", "writer", "", 404, "NOT_FOUND", ""},
	}
	for _, tc := range cases {
		code, env := call(t, h, tc.method, tc.path, tc.token, tc.body)
		if code != tc.status || env.Meta.Code != tc.code {
			t.Errorf("%s %s: got %d %s, want %d %s", tc.method, tc.path, code, env.Meta.Code, tc.status, tc.code)
			continue
		}
		if env.Meta.Error == nil || string(env.Data) != "null" {
			t.Errorf("%s %s: error responses need meta.error and data:null", tc.method, tc.path)
		}
		if tc.field != "" && (len(env.Meta.Error.Details) == 0 || env.Meta.Error.Details[0].Field != tc.field) {
			t.Errorf("%s %s: details %+v, want field %s", tc.method, tc.path, env.Meta.Error.Details, tc.field)
		}
	}
}
