// Package apperror defines the application error contract shared by usecases and the HTTP layer.
// Usecases return *Error; handlers turn it into an HTTP status and response without knowing the cause.
package apperror

import (
	"errors"
	"net/http"
)

// Kind is the error category. It alone decides the HTTP status.
type Kind int

const (
	KindInternal Kind = iota
	KindValidation
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindBusinessRule
	KindTooManyRequests
	KindUnavailable
	KindMethodNotAllowed
)

// Stable codes clients may depend on. Feature specific codes (e.g. CATEGORY_NOT_FOUND) live with the feature.
const (
	CodeValidation      = "VALIDATION_ERROR"
	CodeInvalidQuery    = "INVALID_QUERY_PARAMETER"
	CodeUnauthorized    = "UNAUTHORIZED"
	CodeForbidden       = "FORBIDDEN"
	CodeNotFound        = "NOT_FOUND"
	CodeConflict        = "CONFLICT"
	CodeTooManyRequests = "TOO_MANY_REQUESTS"
	CodeUnavailable     = "SERVICE_UNAVAILABLE"
	CodeInternal        = "INTERNAL_ERROR"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type Error struct {
	Kind    Kind
	Code    string
	Message string // safe to show to clients
	Details []FieldError
	Err     error // internal cause, logged but never sent to clients
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.Err }

func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// Wrap keeps cause for logs while the client only sees code and message.
func (e *Error) Wrap(cause error) *Error {
	cp := *e
	cp.Err = cause
	return &cp
}

func Validation(message string, details ...FieldError) *Error {
	return &Error{Kind: KindValidation, Code: CodeValidation, Message: message, Details: details}
}

func InvalidQuery(details []FieldError) *Error {
	return &Error{Kind: KindValidation, Code: CodeInvalidQuery, Message: "invalid query parameter", Details: details}
}

func NotFound(code, message string) *Error { return New(KindNotFound, code, message) }
func Conflict(code, message string) *Error { return New(KindConflict, code, message) }
func BusinessRule(code, message string) *Error {
	return New(KindBusinessRule, code, message)
}
func Unauthorized(message string) *Error { return New(KindUnauthorized, CodeUnauthorized, message) }
func Forbidden(message string) *Error    { return New(KindForbidden, CodeForbidden, message) }

func Unavailable(cause error) *Error {
	return &Error{Kind: KindUnavailable, Code: CodeUnavailable, Message: "service temporarily unavailable", Err: cause}
}

func Internal(cause error) *Error {
	return &Error{Kind: KindInternal, Code: CodeInternal, Message: "internal server error", Err: cause}
}

// From converts any error into *Error. Unknown errors become internal errors so nothing leaks to clients.
func From(err error) *Error {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr
	}
	return Internal(err)
}

func HTTPStatus(kind Kind) int {
	switch kind {
	case KindValidation:
		return http.StatusBadRequest
	case KindUnauthorized:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindBusinessRule:
		return http.StatusUnprocessableEntity
	case KindTooManyRequests:
		return http.StatusTooManyRequests
	case KindUnavailable:
		return http.StatusServiceUnavailable
	case KindMethodNotAllowed:
		return http.StatusMethodNotAllowed
	default:
		return http.StatusInternalServerError
	}
}
