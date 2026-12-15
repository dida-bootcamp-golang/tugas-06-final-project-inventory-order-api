package dto

import (
	"time"

	"inventory-order-api/internal/entity"
)

// ProductRequest has no stock field: an unknown "stock" key is rejected with 400 (DisallowUnknownFields).
// Price is a pointer so that 0 is accepted while a missing price is not.
type ProductRequest struct {
	SKU         string `json:"sku" binding:"required,sku"`
	Name        string `json:"name" binding:"required,notblank,max=150"`
	Description string `json:"description" binding:"max=2000"`
	CategoryID  int64  `json:"category_id" binding:"required,gt=0"`
	Price       *int64 `json:"price" binding:"required,gte=0"`
	IsActive    *bool  `json:"is_active"`
}

func (r ProductRequest) ToWrite() entity.ProductWrite {
	return entity.ProductWrite{
		SKU: r.SKU, Name: r.Name, Description: r.Description,
		CategoryID: r.CategoryID, Price: *r.Price, IsActive: r.IsActive,
	}
}

type CategoryRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ProductResponse struct {
	ID          int64       `json:"id"`
	SKU         string      `json:"sku"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Category    CategoryRef `json:"category"`
	Price       int64       `json:"price"`
	Stock       int64       `json:"stock"`
	IsActive    bool        `json:"is_active"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

func NewProductResponse(p entity.Product) ProductResponse {
	return ProductResponse{
		ID: p.ID, SKU: p.SKU, Name: p.Name, Description: p.Description,
		Category: CategoryRef{ID: p.Category.ID, Name: p.Category.Name},
		Price:    p.Price, Stock: p.Stock, IsActive: p.IsActive,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func NewProductResponses(items []entity.Product) []ProductResponse {
	out := make([]ProductResponse, len(items))
	for i, p := range items {
		out[i] = NewProductResponse(p)
	}
	return out
}
