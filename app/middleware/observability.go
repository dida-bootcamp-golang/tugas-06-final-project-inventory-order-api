package middleware

import (
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"inventory-order-api/common/apperror"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/reqctx"
)

const (
	HeaderRequestID = "X-Request-ID"
	featureKey      = "feature"
)

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestID accepts a well-formed X-Request-ID from the caller or generates a UUIDv7.
// The id is returned in the header, in meta.log_code, and in every log line of the request.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderRequestID)
		if !validRequestID.MatchString(id) {
			id = uuid.Must(uuid.NewV7()).String()
		}
		c.Header(HeaderRequestID, id)
		c.Request = c.Request.WithContext(reqctx.WithRequestID(c.Request.Context(), id))
		c.Next()
	}
}

// Feature tags the request with its feature name for the access log.
func Feature(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(featureKey, name)
		c.Next()
	}
}

// BodyLimit caps request bodies; the JSON binder reports the overflow as a validation error.
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}

// AccessLog writes one structured line per request. It never logs headers or bodies,
// so tokens, passwords and personal data cannot end up in the logs from here.
func AccessLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		attrs := []any{
			"method", c.Request.Method,
			"route", route,
			"status", status,
			"duration_ms", float64(time.Since(start).Microseconds()) / 1000,
			"client_ip", c.ClientIP(),
		}
		if f, ok := c.Get(featureKey); ok {
			attrs = append(attrs, "feature", f)
		}
		level := slog.LevelInfo
		if v, ok := c.Get(api.ErrorKey); ok {
			appErr := v.(*apperror.Error)
			attrs = append(attrs, "error_code", appErr.Code)
			if status >= 500 && appErr.Err != nil {
				attrs = append(attrs, "error", appErr.Err.Error())
			}
		}
		switch {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		}
		log.Log(c.Request.Context(), level, "http request", attrs...)
	}
}

// Recovery turns a panic into a 500 envelope and logs it without echoing anything to the client.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, rec any) {
		log.ErrorContext(c.Request.Context(), "panic recovered", "panic", rec, "route", c.FullPath())
		api.Error(c, apperror.Internal(nil))
	})
}
