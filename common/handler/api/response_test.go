package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type unserializable struct{}

func (unserializable) MarshalJSON() ([]byte, error) { return nil, errors.New("must not be serialized") }

func record(t *testing.T, h gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/", h)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	return w
}

// A payload that cannot be serialized must become a 500 envelope, never a 200 with an empty body.
func TestSuccessWithUnserializableDataIsInternalError(t *testing.T) {
	w := record(t, func(c *gin.Context) { OK(c, "ok", map[string]any{"user": unserializable{}}) })

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	var env struct {
		Meta struct{ Code, Message string } `json:"meta"`
		Data any                            `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("body is not the JSON envelope: %q", w.Body.String())
	}
	if env.Meta.Code != "INTERNAL_ERROR" || env.Data != nil {
		t.Errorf("meta = %+v data = %v", env.Meta, env.Data)
	}
	if strings.Contains(w.Body.String(), "must not be serialized") {
		t.Error("marshal error text leaked to the client")
	}
}

func TestSuccessWritesEnvelope(t *testing.T) {
	w := record(t, func(c *gin.Context) { Created(c, "done", gin.H{"id": 1}) })
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"code":"SUCCESS"`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content-type = %q", ct)
	}
}
