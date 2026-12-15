package route

import (
	"github.com/gin-gonic/gin"

	inventoryHandler "inventory-order-api/app/features/inventory/handler"
	inventoryUsecase "inventory-order-api/app/features/inventory/usecase"
	"inventory-order-api/app/middleware"
	repo "inventory-order-api/internal/repository/postgres"
)

// registerInventory: /api/inventory/v1 — stock changes always go through the ledger.
func registerInventory(r *gin.Engine, dep Dependency) {
	h := inventoryHandler.New(inventoryUsecase.New(repo.NewInventoryRepository(dep.DB), repo.NewTxManager(dep.DB), dep.Logger))
	g := r.Group("/api/inventory/v1", middleware.Feature("inventory"), middleware.Authenticate(dep.Verifier))
	read := middleware.RequirePermission("inventory.read")
	adjust := middleware.RequirePermission("inventory.adjust")
	g.POST("/products/:id/stock-in", adjust, h.StockIn)
	g.POST("/products/:id/stock-out", adjust, h.StockOut)
	g.POST("/products/:id/adjustments", adjust, h.Adjust)
	g.GET("/products/:id/stock-movements", read, h.ListForProduct)
	g.GET("/stock-movements", read, h.List)
}
