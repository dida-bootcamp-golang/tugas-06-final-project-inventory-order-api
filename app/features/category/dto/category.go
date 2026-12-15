package dto

import (
	"time"

	"inventory-order-api/app/features/category/usecase"
	"inventory-order-api/internal/entity"
)

// CategoryRequest is used by create and update (PUT replaces the whole resource).
// Unknown JSON fields are rejected globally, so a client cannot smuggle id or timestamps.
type CategoryRequest struct {
	Name        string `json:"name" binding:"required,notblank,max=100"`
	Description string `json:"description" binding:"max=1000"`
}

func (r CategoryRequest) ToInput() usecase.CategoryInput {
	return usecase.CategoryInput{Name: r.Name, Description: r.Description}
}

type CategoryResponse struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func NewCategoryResponse(c entity.Category) CategoryResponse {
	return CategoryResponse{
		ID:          c.ID,
		Name:        c.Name,
		Description: c.Description,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

func NewCategoryResponses(items []entity.Category) []CategoryResponse {
	out := make([]CategoryResponse, len(items))
	for i, c := range items {
		out[i] = NewCategoryResponse(c)
	}
	return out
}
