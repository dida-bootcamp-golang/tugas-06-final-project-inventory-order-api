package middleware

import (
	"context"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"inventory-order-api/common/apperror"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/reqctx"
	"inventory-order-api/internal/entity"
)

const principalKey = "principal"

// SessionVerifier validates a bearer token and returns the caller. The auth feature implements it
// (JWT signature and claims, Redis session match, security_version check). It must fail closed:
// any infrastructure error is returned as an error, never as a valid principal.
type SessionVerifier interface {
	Verify(ctx context.Context, token string) (entity.Principal, error)
}

// Authenticate requires a valid "Authorization: Bearer <token>" header.
// Malformed headers are rejected with 401 instead of panicking (instructor boilerplate issue B2).
func Authenticate(v SessionVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			api.Error(c, apperror.Unauthorized("missing or malformed bearer token"))
			return
		}
		p, err := v.Verify(c.Request.Context(), token)
		if err != nil {
			api.Error(c, err)
			return
		}
		c.Set(principalKey, p)
		c.Request = c.Request.WithContext(reqctx.WithUserID(c.Request.Context(), p.UserID))
		c.Next()
	}
}

// RequirePermission allows the request only if the principal has every listed permission.
func RequirePermission(permissions ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := CurrentPrincipal(c)
		if !ok {
			api.Error(c, apperror.Unauthorized("authentication required"))
			return
		}
		for _, perm := range permissions {
			if !p.Can(perm) {
				api.Error(c, apperror.Forbidden("you do not have permission to perform this action"))
				return
			}
		}
		c.Next()
	}
}

func CurrentPrincipal(c *gin.Context) (entity.Principal, bool) {
	v, ok := c.Get(principalKey)
	if !ok {
		return entity.Principal{}, false
	}
	p, ok := v.(entity.Principal)
	return p, ok
}

func bearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, " \t") {
		return "", false
	}
	return token, true
}

// NotConfiguredVerifier is wired until the auth feature exists: every protected route fails closed with 503.
type NotConfiguredVerifier struct{}

var errAuthNotConfigured = errors.New("session verifier not configured")

func (NotConfiguredVerifier) Verify(context.Context, string) (entity.Principal, error) {
	return entity.Principal{}, apperror.Unavailable(errAuthNotConfigured)
}
