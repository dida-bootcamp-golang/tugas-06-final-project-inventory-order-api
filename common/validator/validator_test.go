package validator

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"inventory-order-api/common/apperror"
)

type req struct {
	Name  string `json:"name" binding:"required,notblank,max=5"`
	Qty   int    `json:"qty" binding:"gt=0"`
	Items []struct {
		ID int64 `json:"id" binding:"gt=0"`
	} `json:"items" binding:"dive"`
}

func bind(t *testing.T, body string, limit int64) *apperror.Error {
	t.Helper()
	Setup()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if limit > 0 {
		c.Request.Body = http.MaxBytesReader(w, c.Request.Body, limit)
	}
	var r req
	err := BindJSON(c, &r)
	if err == nil {
		return nil
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("not an apperror: %v", err)
	}
	return appErr
}

func TestBindJSON(t *testing.T) {
	cases := []struct {
		name, body, wantField, wantMsg string
		limit                          int64
	}{
		{name: "valid", body: `{"name":"ab","qty":1}`},
		{name: "empty body", body: ``, wantMsg: "request body is required"},
		{name: "broken json", body: `{"name":`, wantMsg: "request body is not valid JSON"},
		{name: "wrong type", body: `{"name":"ab","qty":"1"}`, wantField: "qty"},
		{name: "unknown field (mass assignment)", body: `{"name":"ab","qty":1,"role":"admin"}`, wantField: "role"},
		{name: "blank", body: `{"name":"   ","qty":1}`, wantField: "name"},
		{name: "too long", body: `{"name":"abcdef","qty":1}`, wantField: "name"},
		{name: "nested path", body: `{"name":"ab","qty":1,"items":[{"id":1},{"id":0}]}`, wantField: "items[1].id"},
		{name: "body limit", body: `{"name":"ab","qty":1}`, limit: 5, wantMsg: "request body is too large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := bind(t, tc.body, tc.limit)
			if tc.wantField == "" && tc.wantMsg == "" {
				if got != nil {
					t.Fatalf("unexpected error %v", got)
				}
				return
			}
			if got == nil || got.Code != apperror.CodeValidation {
				t.Fatalf("got %v, want VALIDATION_ERROR", got)
			}
			if tc.wantMsg != "" && got.Message != tc.wantMsg {
				t.Errorf("message = %q, want %q", got.Message, tc.wantMsg)
			}
			if tc.wantField != "" && (len(got.Details) == 0 || got.Details[0].Field != tc.wantField) {
				t.Errorf("details = %+v, want field %s", got.Details, tc.wantField)
			}
		})
	}
}
