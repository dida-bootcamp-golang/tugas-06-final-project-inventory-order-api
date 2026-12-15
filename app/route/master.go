package route

import (
	"github.com/gin-gonic/gin"

	categoryHandler "inventory-order-api/app/features/category/handler"
	categoryUsecase "inventory-order-api/app/features/category/usecase"
	customerHandler "inventory-order-api/app/features/customer/handler"
	customerUsecase "inventory-order-api/app/features/customer/usecase"
	productHandler "inventory-order-api/app/features/product/handler"
	productUsecase "inventory-order-api/app/features/product/usecase"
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

	product := productHandler.New(productUsecase.New(repo.NewProductRepository(dep.DB), dep.Logger))
	products := r.Group("/api/master/v1/products", middleware.Feature("product"), auth)
	{
		read := middleware.RequirePermission("product.read")
		write := middleware.RequirePermission("product.write")
		products.GET("", read, product.List)
		products.GET("/:id", read, product.Get)
		products.POST("", write, product.Create)
		products.PUT("/:id", write, product.Update)
		products.DELETE("/:id", write, product.Delete)
	}

	customer := customerHandler.New(customerUsecase.New(repo.NewCustomerRepository(dep.DB), dep.Logger))
	customers := r.Group("/api/master/v1/customers", middleware.Feature("customer"), auth)
	{
		read := middleware.RequirePermission("customer.read")
		write := middleware.RequirePermission("customer.write")
		customers.GET("", read, customer.List)
		customers.GET("/:id", read, customer.Get)
		customers.POST("", write, customer.Create)
		customers.PUT("/:id", write, customer.Update)
		customers.DELETE("/:id", middleware.RequirePermission("customer.delete"), customer.Delete)
	}
}
