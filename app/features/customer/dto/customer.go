package dto

import (
	"time"

	"inventory-order-api/internal/entity"
)

// CustomerRequest: email "" or omitted = no email. omitempty lets validation skip the email/phone
// format checks when the value is empty.
type CustomerRequest struct {
	Name     string `json:"name" binding:"required,notblank,max=150"`
	Email    string `json:"email" binding:"omitempty,email,max=254"`
	Phone    string `json:"phone" binding:"omitempty,phone"`
	Address  string `json:"address" binding:"max=1000"`
	IsActive *bool  `json:"is_active"`
}

func (r CustomerRequest) ToWrite() entity.CustomerWrite {
	return entity.CustomerWrite{Name: r.Name, Email: &r.Email, Phone: r.Phone, Address: r.Address, IsActive: r.IsActive}
}

type CustomerResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     *string   `json:"email"` // null when the customer has no email
	Phone     string    `json:"phone"`
	Address   string    `json:"address"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func NewCustomerResponse(c entity.Customer) CustomerResponse {
	return CustomerResponse{
		ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Address: c.Address,
		IsActive: c.IsActive, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func NewCustomerResponses(items []entity.Customer) []CustomerResponse {
	out := make([]CustomerResponse, len(items))
	for i, c := range items {
		out[i] = NewCustomerResponse(c)
	}
	return out
}
