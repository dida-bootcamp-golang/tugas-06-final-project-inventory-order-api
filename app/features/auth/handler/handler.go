package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/auth/dto"
	"inventory-order-api/app/features/auth/usecase"
	"inventory-order-api/app/middleware"
	"inventory-order-api/common/apperror"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/validator"
)

type Handler interface {
	Register(c *gin.Context)
	Login(c *gin.Context)
	Logout(c *gin.Context)
	Me(c *gin.Context)
}

type handler struct{ uc usecase.Usecase }

func New(uc usecase.Usecase) Handler { return &handler{uc: uc} }

// Register POST /api/auth/v1/register
func (h *handler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	u, err := h.uc.Register(c.Request.Context(), req.ToInput())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.Created(c, "user registered", dto.NewUserResponse(u))
}

// Login POST /api/auth/v1/login
func (h *handler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	res, err := h.uc.Login(c.Request.Context(), req.ToInput())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "login successful", dto.NewLoginResponse(res, time.Now()))
}

// Logout POST /api/auth/v1/logout (authenticated)
func (h *handler) Logout(c *gin.Context) {
	p, ok := middleware.CurrentPrincipal(c)
	if !ok {
		api.Error(c, apperror.Unauthorized("authentication required"))
		return
	}
	if err := h.uc.Logout(c.Request.Context(), p); err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "logged out", nil)
}

// Me GET /api/auth/v1/me (authenticated)
func (h *handler) Me(c *gin.Context) {
	p, ok := middleware.CurrentPrincipal(c)
	if !ok {
		api.Error(c, apperror.Unauthorized("authentication required"))
		return
	}
	u, err := h.uc.Me(c.Request.Context(), p)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "current user", dto.NewUserResponse(u))
}
