// Package route is the composition root for HTTP: it builds the engine, global middleware,
// and wires repository -> usecase -> handler for every feature (constructor injection).
package route

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	authUsecase "inventory-order-api/app/features/auth/usecase"
	"inventory-order-api/app/middleware"
	"inventory-order-api/common/apperror"
	"inventory-order-api/common/config"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/validator"
	"inventory-order-api/internal/security"
)

type Dependency struct {
	Config   config.Config
	Logger   *slog.Logger
	DB       *gorm.DB
	Redis    *redis.Client
	Auth     authUsecase.Usecase // nil only in tests that exercise other features
	Verifier middleware.SessionVerifier
}

func New(dep Dependency) *gin.Engine {
	// Gin's debug route dump is plain text and would break the JSON log stream.
	if dep.Config.Log.Level != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}
	validator.Setup()

	r := gin.New()
	r.HandleMethodNotAllowed = true
	_ = r.SetTrustedProxies(nil) // ClientIP() uses the socket address unless a proxy is configured
	r.Use(
		middleware.RequestID(),
		middleware.AccessLog(dep.Logger),
		middleware.Recovery(dep.Logger),
		middleware.BodyLimit(dep.Config.HTTP.MaxBodyBytes),
	)
	r.NoRoute(func(c *gin.Context) { api.Error(c, apperror.NotFound(apperror.CodeNotFound, "route not found")) })
	r.NoMethod(func(c *gin.Context) {
		api.Error(c, apperror.New(apperror.KindMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed"))
	})

	registerHealth(r, dep)
	if dep.Auth != nil {
		registerAuth(r, dep)
		hasher, err := security.NewPasswordHasher(dep.Config.Auth.BcryptCost)
		if err != nil {
			panic("route: " + err.Error()) // unreachable: NewAuth already accepted the same cost
		}
		registerUsers(r, dep, hasher)
	}
	registerMaster(r, dep)
	registerInventory(r, dep)
	registerSales(r, dep)
	return r
}
