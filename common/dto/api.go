package dto

import "inventory-order-api/common/apperror"

// ApiResponse follows the instructor's CONTRACT.md envelope: meta + data.
type ApiResponse struct {
	Meta Meta `json:"meta"`
	Data any  `json:"data"`
}

type Meta struct {
	LogCode string     `json:"log_code"` // request id, also sent as X-Request-ID
	Code    string     `json:"code"`     // stable machine readable code
	Title   string     `json:"title"`
	Message string     `json:"message"`
	Time    string     `json:"time"`
	Error   *MetaError `json:"error"` // null on success
}

type MetaError struct {
	Code    string                `json:"code"`
	Details []apperror.FieldError `json:"details"`
}

type ListData[T any] struct {
	Items      []T        `json:"items"`
	Pagination Pagination `json:"pagination"`
}

type Pagination struct {
	TotalData   int64 `json:"total_data"`
	Limit       int   `json:"limit"`
	TotalPages  int64 `json:"total_pages"`
	CurrentPage int   `json:"current_page"`
}

func NewPagination(total int64, page, limit int) Pagination {
	pages := (total + int64(limit) - 1) / int64(limit)
	return Pagination{TotalData: total, Limit: limit, TotalPages: pages, CurrentPage: page}
}
