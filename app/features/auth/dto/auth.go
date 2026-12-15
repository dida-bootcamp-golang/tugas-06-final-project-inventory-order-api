package dto

import (
	"time"

	"inventory-order-api/app/features/auth/usecase"
	"inventory-order-api/internal/entity"
)

// RegisterRequest has no role, status or version field; unknown JSON fields are rejected globally.
// Password length is enforced in bytes by the usecase (INVALID_PASSWORD), not here.
type RegisterRequest struct {
	Name     string `json:"name" binding:"required,notblank,max=100"`
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required"`
}

func (r RegisterRequest) ToInput() usecase.RegisterInput {
	return usecase.RegisterInput{Name: r.Name, Email: r.Email, Password: r.Password}
}

// LoginRequest does not validate the email format: any wrong input gets the same INVALID_CREDENTIALS.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,max=254"`
	Password string `json:"password" binding:"required"`
}

func (r LoginRequest) ToInput() usecase.LoginInput {
	return usecase.LoginInput{Email: r.Email, Password: r.Password}
}

// UserResponse is the only shape a user is written in. It is built from entity.User, never AuthUser.
type UserResponse struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Email       string    `json:"email"`
	IsActive    bool      `json:"is_active"`
	Roles       []string  `json:"roles"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func NewUserResponse(u entity.User) UserResponse {
	return UserResponse{
		ID:          u.ID,
		Name:        u.Name,
		Email:       u.Email,
		IsActive:    u.IsActive,
		Roles:       u.Roles,
		Permissions: u.Permissions,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

type LoginResponse struct {
	AccessToken string       `json:"access_token"`
	TokenType   string       `json:"token_type"`
	ExpiresIn   int64        `json:"expires_in"` // seconds
	ExpiresAt   time.Time    `json:"expires_at"`
	User        UserResponse `json:"user"`
}

func NewLoginResponse(r usecase.LoginResult, now time.Time) LoginResponse {
	return LoginResponse{
		AccessToken: r.AccessToken.Reveal(), // the one place the token leaves the Secret wrapper
		TokenType:   "Bearer",
		ExpiresIn:   int64(r.ExpiresAt.Sub(now).Seconds()),
		ExpiresAt:   r.ExpiresAt,
		User:        NewUserResponse(r.User),
	}
}
