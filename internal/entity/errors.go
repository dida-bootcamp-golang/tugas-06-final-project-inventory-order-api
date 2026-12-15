// Package entity holds domain types shared by usecases and repositories.
// It must not import Gin, GORM, Redis or any delivery/persistence package.
package entity

import "errors"

// Persistence outcomes reported by repositories. Usecases translate them into
// feature specific apperror codes (e.g. ErrNotFound -> CATEGORY_NOT_FOUND).
var (
	ErrNotFound         = errors.New("record not found")
	ErrDuplicate        = errors.New("duplicate record")
	ErrReferenced       = errors.New("record is still referenced")
	ErrInvalidReference = errors.New("referenced record does not exist")
	// ErrInsufficientStock: a conditional stock update matched no row although the product exists.
	ErrInsufficientStock = errors.New("insufficient stock")
	// ErrOutOfRange: a numeric value does not fit its column (SQLSTATE 22003), e.g. stock overflow.
	ErrOutOfRange = errors.New("numeric value out of range")
	// ErrStateConflict: a conditional state transition matched no row although the record exists.
	ErrStateConflict = errors.New("record is not in the required state")
)
