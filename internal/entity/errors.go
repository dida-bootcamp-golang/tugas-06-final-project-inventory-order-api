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
)
