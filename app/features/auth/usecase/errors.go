package usecase

import "inventory-order-api/common/apperror"

// Client facing auth errors. Codes are part of the API contract (docs/API.md).
var (
	ErrEmailTaken = apperror.Conflict("EMAIL_TAKEN", "email is already registered")

	ErrInvalidPassword = &apperror.Error{
		Kind:    apperror.KindValidation,
		Code:    "INVALID_PASSWORD",
		Message: "validation failed",
		Details: []apperror.FieldError{{Field: "password", Message: "must be between 8 and 72 bytes"}},
	}

	// Same error for "no such email" and "wrong password": the response must not reveal which one it was.
	ErrInvalidCredentials = apperror.New(apperror.KindUnauthorized, "INVALID_CREDENTIALS", "invalid email or password")
	ErrAccountDisabled    = apperror.New(apperror.KindForbidden, "ACCOUNT_DISABLED", "account is disabled")
	ErrLoginRetry         = apperror.Conflict("LOGIN_RETRY", "account access changed during login, please log in again")

	ErrTokenExpired   = apperror.New(apperror.KindUnauthorized, "TOKEN_EXPIRED", "access token has expired")
	ErrUnauthorized   = apperror.Unauthorized("invalid access token")
	ErrSessionRevoked = apperror.New(apperror.KindUnauthorized, "SESSION_REVOKED", "session is no longer valid, please log in again")
)
