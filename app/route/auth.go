package route

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	authHandler "inventory-order-api/app/features/auth/handler"
	authUsecase "inventory-order-api/app/features/auth/usecase"
	"inventory-order-api/app/middleware"
	"inventory-order-api/common/config"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/repository/redisstore"
	"inventory-order-api/internal/security"
)

// NewAuth builds the auth usecase. It is separate from New because it can fail on bad
// JWT or bcrypt config, and because the same value is also the SessionVerifier.
func NewAuth(cfg config.Config, db *gorm.DB, rdb *redis.Client, log *slog.Logger) (authUsecase.Usecase, error) {
	secret, err := cfg.JWT.SecretBytes()
	if err != nil {
		return nil, err
	}
	tokens, err := security.NewTokenManager(secret, cfg.JWT.Issuer, cfg.JWT.Audience, cfg.JWT.AccessTTL)
	if err != nil {
		return nil, err
	}
	hasher, err := security.NewPasswordHasher(cfg.Auth.BcryptCost)
	if err != nil {
		return nil, err
	}
	return authUsecase.New(repo.NewUserRepository(db), redisstore.NewSessionStore(rdb), hasher, tokens, log), nil
}

// registerAuth: /api/auth/v1 — register and login are public, logout and me need a valid session.
func registerAuth(r *gin.Engine, dep Dependency) {
	h := authHandler.New(dep.Auth)
	g := r.Group("/api/auth/v1", middleware.Feature("auth"))
	g.POST("/register", h.Register)
	g.POST("/login", h.Login)
	g.POST("/logout", middleware.Authenticate(dep.Verifier), h.Logout)
	g.GET("/me", middleware.Authenticate(dep.Verifier), h.Me)
}
