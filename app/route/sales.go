package route

import (
	"github.com/gin-gonic/gin"

	orderHandler "inventory-order-api/app/features/order/handler"
	orderUsecase "inventory-order-api/app/features/order/usecase"
	"inventory-order-api/app/middleware"
	repo "inventory-order-api/internal/repository/postgres"
)

// registerSales: /api/sales/v1/orders — order creation and state changes are single transactions.
func registerSales(r *gin.Engine, dep Dependency) {
	uc := orderUsecase.New(repo.NewOrderRepository(dep.DB), repo.NewInventoryRepository(dep.DB), repo.NewTxManager(dep.DB), dep.Logger)
	h := orderHandler.New(uc)
	g := r.Group("/api/sales/v1/orders", middleware.Feature("order"), middleware.Authenticate(dep.Verifier))
	g.POST("", middleware.RequirePermission("order.create"), h.Create)
	g.GET("", middleware.RequirePermission("order.read"), h.List)
	g.GET("/:id", middleware.RequirePermission("order.read"), h.Get)
	g.POST("/:id/complete", middleware.RequirePermission("order.complete"), h.Complete)
	g.POST("/:id/cancel", middleware.RequirePermission("order.cancel"), h.Cancel)
}
