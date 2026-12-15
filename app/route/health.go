package route

import (
	"context"
	"errors"
	"time"

	"github.com/gin-gonic/gin"

	"inventory-order-api/common/apperror"
	"inventory-order-api/common/handler/api"
)

// registerHealth: /healthz says the process is alive; /readyz says it can serve traffic (DB and Redis reachable).
func registerHealth(r *gin.Engine, dep Dependency) {
	r.GET("/healthz", func(c *gin.Context) { api.OK(c, "alive", gin.H{"status": "ok"}) })

	r.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		checks := gin.H{"postgres": "ok", "redis": "ok"}
		var failed error
		if sqlDB, err := dep.DB.DB(); err != nil || sqlDB.PingContext(ctx) != nil {
			checks["postgres"] = "unavailable"
			failed = errors.New("postgres not ready")
		}
		if err := dep.Redis.Ping(ctx).Err(); err != nil {
			checks["redis"] = "unavailable"
			failed = errors.Join(failed, errors.New("redis not ready"))
		}
		if failed != nil {
			api.Error(c, apperror.Unavailable(failed))
			return
		}
		api.OK(c, "ready", checks)
	})
}
