package route

import (
	"github.com/gin-gonic/gin"

	categoryHandler "inventory-order-api/app/features/category/handler"
	categoryUsecase "inventory-order-api/app/features/category/usecase"
	"inventory-order-api/app/middleware"
	repo "inventory-order-api/internal/repository/postgres"
)

// registerMaster: /api/master/v1 — catalog and customer master data. Every route is protected.
func registerMaster(r *gin.Engine, dep Dependency) {
	auth := middleware.Authenticate(dep.Verifier)

	category := categoryHandler.New(categoryUsecase.New(repo.NewCategoryRepository(dep.DB), dep.Logger))
	categories := r.Group("/api/master/v1/categories", middleware.Feature("category"), auth)
	{
		read := middleware.RequirePermission("category.read")
		write := middleware.RequirePermission("category.write")
		categories.GET("", read, category.List)
		categories.GET("/:id", read, category.Get)
		categories.POST("", write, category.Create)
		categories.PUT("/:id", write, category.Update)
		categories.DELETE("/:id", write, category.Delete)
	}
}
