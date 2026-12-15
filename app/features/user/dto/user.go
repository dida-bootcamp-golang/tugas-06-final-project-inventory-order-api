package dto

import (
	authdto "inventory-order-api/app/features/auth/dto"
	"inventory-order-api/internal/entity"
)

// UserResponse is shared with the auth feature so a user always has one public shape.
type UserResponse = authdto.UserResponse

var NewUserResponse = authdto.NewUserResponse

func NewUserResponses(items []entity.User) []UserResponse {
	out := make([]UserResponse, len(items))
	for i, u := range items {
		out[i] = NewUserResponse(u)
	}
	return out
}

type UpdateProfileRequest struct {
	Name  string `json:"name" binding:"required,notblank,max=100"`
	Email string `json:"email" binding:"required,email,max=254"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required"`
}

// SetStatusRequest: pointer so that false is accepted while a missing value is not.
type SetStatusRequest struct {
	IsActive *bool `json:"is_active" binding:"required"`
}

type ReplaceRolesRequest struct {
	RoleCodes []string `json:"role_codes" binding:"required,min=1,max=10,dive,required,max=50"`
}

// ReplacePermissionsRequest: an empty list removes every permission from the role.
type ReplacePermissionsRequest struct {
	PermissionCodes []string `json:"permission_codes" binding:"required,max=100,dive,required,max=100"`
}

type RoleResponse struct {
	ID          int64    `json:"id"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsDefault   bool     `json:"is_default"`
	Permissions []string `json:"permissions"`
}

func NewRoleResponse(r entity.Role) RoleResponse {
	return RoleResponse{ID: r.ID, Code: r.Code, Name: r.Name, Description: r.Description, IsDefault: r.IsDefault, Permissions: r.Permissions}
}

func NewRoleResponses(items []entity.Role) []RoleResponse {
	out := make([]RoleResponse, len(items))
	for i, r := range items {
		out[i] = NewRoleResponse(r)
	}
	return out
}
