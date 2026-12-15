package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"

	// DefaultConfigFile is optional: env vars alone are enough to run the app.
	DefaultConfigFile = "environment/config.json"
	minSecretBytes    = 32
)

type Config struct {
	App      AppConfig      `mapstructure:"app"`
	HTTP     HTTPConfig     `mapstructure:"http"`
	Postgres PostgresConfig `mapstructure:"postgres"`
	Redis    RedisConfig    `mapstructure:"redis"`
	JWT      JWTConfig      `mapstructure:"jwt"`
	Auth     AuthConfig     `mapstructure:"auth"`
	Log      LogConfig      `mapstructure:"log"`
}

type AppConfig struct {
	Name string `mapstructure:"name"`
	Env  string `mapstructure:"env"`
	Port int    `mapstructure:"port"`
}

type HTTPConfig struct {
	ReadHeaderTimeout time.Duration `mapstructure:"read_header_timeout"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout"`
	WriteTimeout      time.Duration `mapstructure:"write_timeout"`
	IdleTimeout       time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout   time.Duration `mapstructure:"shutdown_timeout"`
	MaxBodyBytes      int64         `mapstructure:"max_body_bytes"`
}

type PostgresConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	LogSQL          bool          `mapstructure:"log_sql"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type JWTConfig struct {
	// Secret is base64 encoded and must decode to at least 32 bytes (256 bits).
	Secret    string        `mapstructure:"secret"`
	Issuer    string        `mapstructure:"issuer"`
	Audience  string        `mapstructure:"audience"`
	AccessTTL time.Duration `mapstructure:"access_ttl"`
}

type AuthConfig struct {
	BcryptCost int `mapstructure:"bcrypt_cost"`
}

type LogConfig struct {
	Level string `mapstructure:"level"`
}

// defaults also registers every key with viper, which AutomaticEnv needs for Unmarshal to see env overrides.
var defaults = map[string]any{
	"app.name": "inventory-order-api",
	"app.env":  EnvDevelopment,
	"app.port": 8090,

	"http.read_header_timeout": "5s",
	"http.read_timeout":        "15s",
	"http.write_timeout":       "15s",
	"http.idle_timeout":        "60s",
	"http.shutdown_timeout":    "10s",
	"http.max_body_bytes":      1 << 20,

	"postgres.dsn":               "",
	"postgres.max_open_conns":    20,
	"postgres.max_idle_conns":    5,
	"postgres.conn_max_lifetime": "30m",
	"postgres.log_sql":           false,

	"redis.addr":     "",
	"redis.password": "",
	"redis.db":       0,

	"jwt.secret":     "",
	"jwt.issuer":     "inventory-order-api",
	"jwt.audience":   "inventory-order-api",
	"jwt.access_ttl": "15m",

	"auth.bcrypt_cost": 12,

	"log.level": "info",
}

// Load reads configuration with precedence: APP_* env vars > JSON file > defaults.
// file may be empty; a missing file is only an error when it was set explicitly.
func Load(file string) (Config, error) {
	v := viper.New()
	for k, val := range defaults {
		v.SetDefault(k, val)
	}

	explicit := file != ""
	if !explicit {
		file = os.Getenv("APP_CONFIG_FILE")
		explicit = file != ""
	}
	if file == "" {
		file = DefaultConfigFile
	}
	v.SetConfigFile(file)
	v.SetConfigType("json")
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if explicit || !(errors.As(err, &notFound) || errors.Is(err, os.ErrNotExist)) {
			return Config{}, fmt.Errorf("read config file %s: %w", file, err)
		}
	}

	v.SetEnvPrefix("APP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	switch c.App.Env {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		add("app.env must be one of development, test, production")
	}
	if c.App.Name == "" {
		add("app.name is required")
	}
	if c.App.Port < 1 || c.App.Port > 65535 {
		add("app.port must be between 1 and 65535")
	}
	if c.HTTP.ReadHeaderTimeout <= 0 || c.HTTP.ShutdownTimeout <= 0 {
		add("http timeouts must be positive")
	}
	if c.HTTP.MaxBodyBytes <= 0 {
		add("http.max_body_bytes must be positive")
	}
	if c.Postgres.DSN == "" {
		add("postgres.dsn is required (APP_POSTGRES_DSN)")
	}
	if c.Postgres.MaxOpenConns < 1 || c.Postgres.MaxIdleConns < 0 {
		add("postgres pool sizes are invalid")
	}
	if c.Redis.Addr == "" {
		add("redis.addr is required (APP_REDIS_ADDR)")
	}
	if _, err := c.JWT.SecretBytes(); err != nil {
		errs = append(errs, err)
	}
	if c.JWT.Issuer == "" || c.JWT.Audience == "" {
		add("jwt.issuer and jwt.audience are required")
	}
	if c.JWT.AccessTTL < time.Minute || c.JWT.AccessTTL > 24*time.Hour {
		add("jwt.access_ttl must be between 1m and 24h")
	}
	if c.Auth.BcryptCost < 10 || c.Auth.BcryptCost > 14 {
		add("auth.bcrypt_cost must be between 10 and 14")
	}
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		add("log.level must be one of debug, info, warn, error")
	}
	return errors.Join(errs...)
}

// SecretBytes decodes the JWT secret. There is deliberately no fallback secret.
func (j JWTConfig) SecretBytes() ([]byte, error) {
	if j.Secret == "" {
		return nil, errors.New("jwt.secret is required (APP_JWT_SECRET, generate with: openssl rand -base64 32)")
	}
	b, err := base64.StdEncoding.DecodeString(j.Secret)
	if err != nil {
		return nil, errors.New("jwt.secret must be base64 encoded")
	}
	if len(b) < minSecretBytes {
		return nil, fmt.Errorf("jwt.secret must decode to at least %d bytes", minSecretBytes)
	}
	return b, nil
}
