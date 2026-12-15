package handler

import (
	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/category/usecase"
)

type Handler interface {
	List(c *gin.Context)
	Get(c *gin.Context)
	Create(c *gin.Context)
	Update(c *gin.Context)
	Delete(c *gin.Context)
}

type handler struct{ uc usecase.Usecase }

func New(uc usecase.Usecase) Handler { return &handler{uc: uc} }
