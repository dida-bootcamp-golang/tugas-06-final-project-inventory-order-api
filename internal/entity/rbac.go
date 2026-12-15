package entity

import (
	"errors"

	"inventory-order-api/common/query"
)

const AdminRole = "admin"

var (
	// ErrUnknownCode: a role or permission code in the request does not exist.
	ErrUnknownCode = errors.New("unknown role or permission code")
)

type UserFilter struct {
	Search   string
	Role     *string
	IsActive *bool
	Sort     query.Sort
	Page     query.Page
}

type Role struct {
	ID          int64
	Code        string
	Name        string
	Description string
	IsDefault   bool
	Permissions []string
}
