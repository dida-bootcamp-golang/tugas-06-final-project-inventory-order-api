package config

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// OpenPostgres opens the pool and pings it. The DSN is never logged.
func OpenPostgres(ctx context.Context, cfg PostgresConfig, log *slog.Logger) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{
		TranslateError: true, // unique/fk/check violations become gorm.ErrDuplicatedKey etc.
		Logger:         sqlLogger{log: log.With("component", "sql"), all: cfg.LogSQL},
		NowFunc:        func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}

// RedisOptions: ContextTimeoutEnabled makes go-redis honour context deadlines on socket reads/writes;
// without it a hung Redis blocks for its own timeouts and retries, ignoring the caller's deadline.
func RedisOptions(cfg RedisConfig) *redis.Options {
	return &redis.Options{Addr: cfg.Addr, Password: cfg.Password, DB: cfg.DB, ContextTimeoutEnabled: true}
}

func OpenRedis(ctx context.Context, cfg RedisConfig) (*redis.Client, error) {
	rdb := redis.NewClient(RedisOptions(cfg))
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return rdb, nil
}

// sqlLogger sends GORM SQL logs to slog with the request id from ctx.
// It implements ParamsFilter so SQL is logged with $1 placeholders: bound values
// (password hashes, emails, ...) never reach the log.
type sqlLogger struct {
	log *slog.Logger
	all bool
}

const slowQuery = 200 * time.Millisecond

func (l sqlLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }
func (l sqlLogger) Info(ctx context.Context, msg string, args ...any) {
	l.log.InfoContext(ctx, fmt.Sprintf(msg, args...))
}
func (l sqlLogger) Warn(ctx context.Context, msg string, args ...any) {
	l.log.WarnContext(ctx, fmt.Sprintf(msg, args...))
}
func (l sqlLogger) Error(ctx context.Context, msg string, args ...any) {
	l.log.ErrorContext(ctx, fmt.Sprintf(msg, args...))
}

func (l sqlLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

func (l sqlLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	slow := elapsed >= slowQuery
	failed := err != nil && !errors.Is(err, gorm.ErrRecordNotFound)
	if !l.all && !slow && !failed {
		return
	}
	sql, rows := fc()
	attrs := []any{"sql", sql, "rows", rows, "duration_ms", float64(elapsed.Microseconds()) / 1000}
	switch {
	case failed:
		// Constraint violations are expected business outcomes; still useful when tracing.
		l.log.WarnContext(ctx, "sql error", append(attrs, "error", err.Error())...)
	case slow:
		l.log.WarnContext(ctx, "slow sql", attrs...)
	default:
		l.log.InfoContext(ctx, "sql", attrs...)
	}
}
