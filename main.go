package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"inventory-order-api/app/route"
	"inventory-order-api/common/config"
	"inventory-order-api/common/logger"
	"inventory-order-api/migrations"
	"inventory-order-api/seeders"
)

const usage = `usage:
  go run . [serve]                 start the HTTP API (default)
  go run . migrate up|down|status|version|reset
  go run . seed                    insert development data (refused in production)`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Configuration is initialised here, in package main, before anything else.
	cfg, err := config.Load("")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	log := logger.New(os.Stdout, cfg.App.Name, cfg.App.Env, cfg.Log.Level)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		return serve(ctx, cfg, log)
	case "migrate":
		if len(args) < 2 {
			return errors.New(usage)
		}
		if args[1] == "reset" && cfg.App.Env == config.EnvProduction {
			return errors.New("migrate reset is disabled when app.env=production")
		}
		return migrate(ctx, cfg, log, args[1])
	case "seed":
		db, err := config.OpenPostgres(ctx, cfg.Postgres, log)
		if err != nil {
			return err
		}
		if sqlDB, err := db.DB(); err == nil {
			defer sqlDB.Close()
		}
		if err := seeders.Run(ctx, db, cfg); err != nil {
			return err
		}
		log.Info("development seed applied")
		return nil
	default:
		return errors.New(usage)
	}
}

func migrate(ctx context.Context, cfg config.Config, log *slog.Logger, command string) error {
	db, err := config.OpenPostgres(ctx, cfg.Postgres, log)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	return migrations.Run(ctx, sqlDB, command)
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.App.Port))
	if err != nil {
		return err
	}
	return serveOn(ctx, cfg, log, ln, nil)
}

// serveOn runs the API on ln until ctx is cancelled, then drains in-flight requests before the deferred
// Redis and Postgres closes run. wrap (nil in production) lets the shutdown test hold a request in flight.
func serveOn(ctx context.Context, cfg config.Config, log *slog.Logger, ln net.Listener, wrap func(http.Handler) http.Handler) error {
	defer ln.Close()
	db, err := config.OpenPostgres(ctx, cfg.Postgres, log)
	if err != nil {
		return err
	}
	sqlDB, _ := db.DB()
	defer func() {
		_ = sqlDB.Close()
		log.Info("postgres connection closed")
	}()

	rdb, err := config.OpenRedis(ctx, cfg.Redis)
	if err != nil {
		return err
	}
	defer func() {
		_ = rdb.Close()
		log.Info("redis connection closed")
	}()

	auth, err := route.NewAuth(cfg, db, rdb, log)
	if err != nil {
		return err
	}
	var handler http.Handler = route.New(route.Dependency{Config: cfg, Logger: log, DB: db, Redis: rdb, Auth: auth, Verifier: auth})
	if wrap != nil {
		handler = wrap(handler)
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("http server listening", "addr", ln.Addr().String())
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Info("shutdown signal received")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	log.Info("http server stopped")
	return nil
}
