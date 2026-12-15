package route

import (
	"github.com/gin-gonic/gin"

	userHandler "inventory-order-api/app/features/user/handler"
	userUsecase "inventory-order-api/app/features/user/usecase"
	"inventory-order-api/app/middleware"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/repository/redisstore"
)

// registerUsers: /api/users/v1 — own profile for every logged-in user, administration by permission.
func registerUsers(r *gin.Engine, dep Dependency, hasher userUsecase.PasswordHasher) {
	uc := userUsecase.New(repo.NewUserRepository(dep.DB), redisstore.NewSessionStore(dep.Redis), hasher, repo.NewTxManager(dep.DB), dep.Logger)
	h := userHandler.New(uc)
	g := r.Group("/api/users/v1", middleware.Feature("user"), middleware.Authenticate(dep.Verifier))
	g.GET("/profile", h.Profile)
	g.PUT("/profile", h.UpdateProfile)
	g.PUT("/profile/password", h.ChangePassword)
	g.GET("/users", middleware.RequirePermission("user.read"), h.ListUsers)
	g.GET("/users/:id", middleware.RequirePermission("user.read"), h.GetUser)
	g.PATCH("/users/:id/status", middleware.RequirePermission("user.manage"), h.SetStatus)
	g.PUT("/users/:id/roles", middleware.RequirePermission("user.manage"), h.ReplaceRoles)
	g.GET("/roles", middleware.RequirePermission("role.read"), h.ListRoles)
	g.PUT("/roles/:id/permissions", middleware.RequirePermission("role.manage"), h.ReplaceRolePermissions)
}
