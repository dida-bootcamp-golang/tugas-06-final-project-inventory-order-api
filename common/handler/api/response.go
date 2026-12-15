// Package api writes every HTTP response in the meta/data envelope.
package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"inventory-order-api/common/apperror"
	"inventory-order-api/common/dto"
	"inventory-order-api/common/reqctx"
)

// ErrorKey is where the error is stored on the gin context for the access log middleware.
const ErrorKey = "app_error"

var jakarta = time.FixedZone("WIB", 7*60*60)

func Success(c *gin.Context, status int, message string, data any) {
	write(c, status, dto.ApiResponse{
		Meta: dto.Meta{
			LogCode: reqctx.RequestID(c.Request.Context()),
			Code:    "SUCCESS",
			Title:   "Success",
			Message: message,
			Time:    now(),
		},
		Data: data,
	})
}

func OK(c *gin.Context, message string, data any)      { Success(c, http.StatusOK, message, data) }
func Created(c *gin.Context, message string, data any) { Success(c, http.StatusCreated, message, data) }

// Error maps any error to its HTTP status and envelope. Internal causes stay in the logs only.
func Error(c *gin.Context, err error) {
	appErr := apperror.From(err)
	c.Set(ErrorKey, appErr)
	status := apperror.HTTPStatus(appErr.Kind)

	details := appErr.Details
	if details == nil {
		details = []apperror.FieldError{}
	}
	c.Abort()
	write(c, status, dto.ApiResponse{
		Meta: dto.Meta{
			LogCode: reqctx.RequestID(c.Request.Context()),
			Code:    appErr.Code,
			Title:   http.StatusText(status),
			Message: appErr.Message,
			Time:    now(),
			Error:   &dto.MetaError{Code: appErr.Code, Details: details},
		},
		Data: nil,
	})
}

// write marshals before touching the status code. gin's c.JSON sets the status first, so a
// marshal failure there would still send that status (e.g. 200) with an empty body.
func write(c *gin.Context, status int, body dto.ApiResponse) {
	b, err := json.Marshal(body)
	if err != nil {
		if body.Meta.Code == apperror.CodeInternal {
			// The error envelope itself failed: send a minimal body and stop recursing.
			c.Data(http.StatusInternalServerError, "application/json; charset=utf-8",
				[]byte(`{"meta":{"code":"INTERNAL_ERROR","message":"internal server error"},"data":null}`))
			return
		}
		Error(c, apperror.Internal(err))
		return
	}
	c.Data(status, "application/json; charset=utf-8", b)
}

func now() string { return time.Now().In(jakarta).Format(time.RFC3339) }
