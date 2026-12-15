package handler

import (
	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/user/dto"
	"inventory-order-api/app/features/user/usecase"
	"inventory-order-api/app/middleware"
	"inventory-order-api/common/apperror"
	commondto "inventory-order-api/common/dto"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/query"
	"inventory-order-api/common/validator"
	"inventory-order-api/internal/entity"
)

type Handler interface {
	Profile(c *gin.Context)
	UpdateProfile(c *gin.Context)
	ChangePassword(c *gin.Context)
	ListUsers(c *gin.Context)
	GetUser(c *gin.Context)
	SetStatus(c *gin.Context)
	ReplaceRoles(c *gin.Context)
	ListRoles(c *gin.Context)
	ReplaceRolePermissions(c *gin.Context)
}

type handler struct{ uc usecase.Usecase }

func New(uc usecase.Usecase) Handler { return &handler{uc: uc} }

var sortFields = query.SortSpec{
	Allowed:      map[string]string{"name": "u.name", "email": "u.email", "created_at": "u.created_at"},
	DefaultField: "created_at",
	DefaultDesc:  true,
}

func caller(c *gin.Context) (int64, bool) {
	p, ok := middleware.CurrentPrincipal(c)
	if !ok {
		api.Error(c, apperror.Unauthorized("authentication required"))
		return 0, false
	}
	return p.UserID, true
}

// Profile GET /api/users/v1/profile
func (h *handler) Profile(c *gin.Context) {
	id, ok := caller(c)
	if !ok {
		return
	}
	u, err := h.uc.Profile(c.Request.Context(), id)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "profile retrieved", dto.NewUserResponse(u))
}

// UpdateProfile PUT /api/users/v1/profile
func (h *handler) UpdateProfile(c *gin.Context) {
	id, ok := caller(c)
	if !ok {
		return
	}
	var req dto.UpdateProfileRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	u, err := h.uc.UpdateProfile(c.Request.Context(), id, req.Name, req.Email)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "profile updated", dto.NewUserResponse(u))
}

// ChangePassword PUT /api/users/v1/profile/password — all sessions end; the client must log in again.
func (h *handler) ChangePassword(c *gin.Context) {
	id, ok := caller(c)
	if !ok {
		return
	}
	var req dto.ChangePasswordRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	if err := h.uc.ChangePassword(c.Request.Context(), id, req.CurrentPassword, req.NewPassword); err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "password changed; please log in again", nil)
}

// ListUsers GET /api/users/v1/users?search=&role=&is_active=&sort_by=&sort_order=&page=&limit=
func (h *handler) ListUsers(c *gin.Context) {
	p := query.NewParser(c.Request.URL.Query())
	f := entity.UserFilter{Search: p.Search(), IsActive: p.OptionalBool("is_active"), Sort: p.Sort(sortFields), Page: p.Page()}
	if v := c.Query("role"); v != "" {
		f.Role = &v
	}
	if err := p.Err(); err != nil {
		api.Error(c, err)
		return
	}
	items, total, err := h.uc.ListUsers(c.Request.Context(), f)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "users retrieved", commondto.ListData[dto.UserResponse]{
		Items:      dto.NewUserResponses(items),
		Pagination: commondto.NewPagination(total, f.Page.Page, f.Page.Limit),
	})
}

// GetUser GET /api/users/v1/users/:id
func (h *handler) GetUser(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	u, err := h.uc.GetUser(c.Request.Context(), id)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "user retrieved", dto.NewUserResponse(u))
}

// SetStatus PATCH /api/users/v1/users/:id/status
func (h *handler) SetStatus(c *gin.Context) {
	actor, ok := caller(c)
	if !ok {
		return
	}
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	var req dto.SetStatusRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	u, err := h.uc.SetStatus(c.Request.Context(), actor, id, *req.IsActive)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "user status updated", dto.NewUserResponse(u))
}

// ReplaceRoles PUT /api/users/v1/users/:id/roles
func (h *handler) ReplaceRoles(c *gin.Context) {
	actor, ok := caller(c)
	if !ok {
		return
	}
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	var req dto.ReplaceRolesRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	u, err := h.uc.ReplaceRoles(c.Request.Context(), actor, id, req.RoleCodes)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "user roles updated", dto.NewUserResponse(u))
}

// ListRoles GET /api/users/v1/roles
func (h *handler) ListRoles(c *gin.Context) {
	roles, err := h.uc.ListRoles(c.Request.Context())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "roles retrieved", dto.NewRoleResponses(roles))
}

// ReplaceRolePermissions PUT /api/users/v1/roles/:id/permissions
func (h *handler) ReplaceRolePermissions(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	var req dto.ReplacePermissionsRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	r, err := h.uc.ReplaceRolePermissions(c.Request.Context(), id, req.PermissionCodes)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "role permissions updated", dto.NewRoleResponse(r))
}
