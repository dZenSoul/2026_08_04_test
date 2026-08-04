// Package config loads and validates application configuration.
package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server ServerConfig `yaml:"server"`
	MySQL  MySQLConfig  `yaml:"mysql"`
	Redis  RedisConfig  `yaml:"redis"`
	Auth   AuthConfig   `yaml:"auth"`
	Email  EmailConfig  `yaml:"email"`
	Log    LogConfig    `yaml:"log"`
}

type EmailConfig struct {
	URL              string        `yaml:"url"`
	Timeout          time.Duration `yaml:"timeout"`
	FailureThreshold int           `yaml:"failure_threshold"`
	ResetTimeout     time.Duration `yaml:"reset_timeout"`
}

type AuthConfig struct {
	JWTSecret          string        `yaml:"jwt_secret"`
	TokenTTL           time.Duration `yaml:"token_ttl"`
	AnonymousRateLimit int           `yaml:"anonymous_rate_limit"`
	PrivateRateLimit   int           `yaml:"private_rate_limit"`
	RateLimitWindow    time.Duration `yaml:"rate_limit_window"`
	TrustedProxies     []string      `yaml:"trusted_proxies"`
}

type ServerConfig struct {
	Address             string        `yaml:"address"`
	ReadTimeout         time.Duration `yaml:"read_timeout"`
	WriteTimeout        time.Duration `yaml:"write_timeout"`
	IdleTimeout         time.Duration `yaml:"idle_timeout"`
	ShutdownTimeout     time.Duration `yaml:"shutdown_timeout"`
	MaxRequestBodyBytes int64         `yaml:"max_request_body_bytes"`
}

type LogConfig struct {
	Level string `yaml:"level"`
}

type MySQLConfig struct {
	DSN             string        `yaml:"dsn"`
	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time"`
	PingTimeout     time.Duration `yaml:"ping_timeout"`
}

type RedisConfig struct {
	Address          string        `yaml:"address"`
	Password         string        `yaml:"password"`
	Database         int           `yaml:"database"`
	DialTimeout      time.Duration `yaml:"dial_timeout"`
	ReadTimeout      time.Duration `yaml:"read_timeout"`
	WriteTimeout     time.Duration `yaml:"write_timeout"`
	PingTimeout      time.Duration `yaml:"ping_timeout"`
	CacheTTL         time.Duration `yaml:"cache_ttl"`
	OperationTimeout time.Duration `yaml:"operation_timeout"`
}

// Load reads a YAML file and then applies APP_* environment overrides.
func Load(path string) (Config, error) {
	cfg := Config{
		Server: ServerConfig{MaxRequestBodyBytes: 1 << 20},
		Redis:  RedisConfig{CacheTTL: 5 * time.Minute, OperationTimeout: 500 * time.Millisecond},
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}

	applyEnvironment(&cfg)
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

func applyEnvironment(cfg *Config) {
	overrideString("APP_SERVER_ADDRESS", &cfg.Server.Address)
	overrideDuration("APP_SERVER_READ_TIMEOUT", &cfg.Server.ReadTimeout)
	overrideDuration("APP_SERVER_WRITE_TIMEOUT", &cfg.Server.WriteTimeout)
	overrideDuration("APP_SERVER_IDLE_TIMEOUT", &cfg.Server.IdleTimeout)
	overrideDuration("APP_SERVER_SHUTDOWN_TIMEOUT", &cfg.Server.ShutdownTimeout)
	overrideInt64("APP_SERVER_MAX_REQUEST_BODY_BYTES", &cfg.Server.MaxRequestBodyBytes)
	overrideString("APP_MYSQL_DSN", &cfg.MySQL.DSN)
	overrideInt("APP_MYSQL_MAX_OPEN_CONNS", &cfg.MySQL.MaxOpenConns)
	overrideInt("APP_MYSQL_MAX_IDLE_CONNS", &cfg.MySQL.MaxIdleConns)
	overrideDuration("APP_MYSQL_CONN_MAX_LIFETIME", &cfg.MySQL.ConnMaxLifetime)
	overrideDuration("APP_MYSQL_CONN_MAX_IDLE_TIME", &cfg.MySQL.ConnMaxIdleTime)
	overrideDuration("APP_MYSQL_PING_TIMEOUT", &cfg.MySQL.PingTimeout)
	overrideString("APP_REDIS_ADDRESS", &cfg.Redis.Address)
	overrideString("APP_REDIS_PASSWORD", &cfg.Redis.Password)
	overrideInt("APP_REDIS_DATABASE", &cfg.Redis.Database)
	overrideDuration("APP_REDIS_DIAL_TIMEOUT", &cfg.Redis.DialTimeout)
	overrideDuration("APP_REDIS_READ_TIMEOUT", &cfg.Redis.ReadTimeout)
	overrideDuration("APP_REDIS_WRITE_TIMEOUT", &cfg.Redis.WriteTimeout)
	overrideDuration("APP_REDIS_PING_TIMEOUT", &cfg.Redis.PingTimeout)
	overrideDuration("APP_REDIS_CACHE_TTL", &cfg.Redis.CacheTTL)
	overrideDuration("APP_REDIS_OPERATION_TIMEOUT", &cfg.Redis.OperationTimeout)
	overrideString("APP_AUTH_JWT_SECRET", &cfg.Auth.JWTSecret)
	overrideDuration("APP_AUTH_TOKEN_TTL", &cfg.Auth.TokenTTL)
	overrideInt("APP_AUTH_ANONYMOUS_RATE_LIMIT", &cfg.Auth.AnonymousRateLimit)
	overrideInt("APP_AUTH_PRIVATE_RATE_LIMIT", &cfg.Auth.PrivateRateLimit)
	overrideDuration("APP_AUTH_RATE_LIMIT_WINDOW", &cfg.Auth.RateLimitWindow)
	if value, ok := os.LookupEnv("APP_AUTH_TRUSTED_PROXIES"); ok {
		cfg.Auth.TrustedProxies = splitCommaSeparated(value)
	}
	overrideString("APP_EMAIL_URL", &cfg.Email.URL)
	overrideDuration("APP_EMAIL_TIMEOUT", &cfg.Email.Timeout)
	overrideInt("APP_EMAIL_FAILURE_THRESHOLD", &cfg.Email.FailureThreshold)
	overrideDuration("APP_EMAIL_RESET_TIMEOUT", &cfg.Email.ResetTimeout)
	overrideString("APP_LOG_LEVEL", &cfg.Log.Level)
}

func overrideString(name string, target *string) {
	if value, ok := os.LookupEnv(name); ok {
		*target = value
	}
}

func overrideDuration(name string, target *time.Duration) {
	if value, ok := os.LookupEnv(name); ok {
		// Preserve the invalid value as a non-positive duration so validation
		// reports the setting without ever exposing unrelated environment data.
		duration, err := time.ParseDuration(value)
		if err != nil {
			*target = 0
			return
		}
		*target = duration
	}
}

func overrideInt(name string, target *int) {
	if value, ok := os.LookupEnv(name); ok {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			*target = -1
			return
		}
		*target = parsed
	}
}

func overrideInt64(name string, target *int64) {
	if value, ok := os.LookupEnv(name); ok {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			*target = -1
			return
		}
		*target = parsed
	}
}

func splitCommaSeparated(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func (cfg Config) Validate() error {
	var problems []string
	if strings.TrimSpace(cfg.Server.Address) == "" {
		problems = append(problems, "server.address is required")
	}
	if cfg.Server.ReadTimeout <= 0 {
		problems = append(problems, "server.read_timeout must be positive")
	}
	if cfg.Server.WriteTimeout <= 0 {
		problems = append(problems, "server.write_timeout must be positive")
	}
	if cfg.Server.IdleTimeout <= 0 {
		problems = append(problems, "server.idle_timeout must be positive")
	}
	if cfg.Server.ShutdownTimeout <= 0 {
		problems = append(problems, "server.shutdown_timeout must be positive")
	}
	if cfg.Server.MaxRequestBodyBytes <= 0 {
		problems = append(problems, "server.max_request_body_bytes must be positive")
	}
	if strings.TrimSpace(cfg.MySQL.DSN) == "" {
		problems = append(problems, "mysql.dsn is required")
	}
	if cfg.MySQL.MaxOpenConns <= 0 {
		problems = append(problems, "mysql.max_open_conns must be positive")
	}
	if cfg.MySQL.MaxIdleConns < 0 || cfg.MySQL.MaxIdleConns > cfg.MySQL.MaxOpenConns {
		problems = append(problems, "mysql.max_idle_conns must be between zero and max_open_conns")
	}
	if cfg.MySQL.ConnMaxLifetime <= 0 {
		problems = append(problems, "mysql.conn_max_lifetime must be positive")
	}
	if cfg.MySQL.ConnMaxIdleTime <= 0 {
		problems = append(problems, "mysql.conn_max_idle_time must be positive")
	}
	if cfg.MySQL.PingTimeout <= 0 {
		problems = append(problems, "mysql.ping_timeout must be positive")
	}
	if strings.TrimSpace(cfg.Redis.Address) == "" {
		problems = append(problems, "redis.address is required")
	}
	if cfg.Redis.Database < 0 {
		problems = append(problems, "redis.database must not be negative")
	}
	if cfg.Redis.DialTimeout <= 0 || cfg.Redis.ReadTimeout <= 0 || cfg.Redis.WriteTimeout <= 0 || cfg.Redis.PingTimeout <= 0 {
		problems = append(problems, "redis timeouts must be positive")
	}
	if cfg.Redis.CacheTTL <= 0 {
		problems = append(problems, "redis.cache_ttl must be positive")
	}
	if cfg.Redis.OperationTimeout <= 0 {
		problems = append(problems, "redis.operation_timeout must be positive")
	}
	if len(strings.TrimSpace(cfg.Auth.JWTSecret)) < 32 {
		problems = append(problems, "auth.jwt_secret must be at least 32 characters")
	}
	if cfg.Auth.TokenTTL <= 0 {
		problems = append(problems, "auth.token_ttl must be positive")
	}
	if cfg.Auth.AnonymousRateLimit <= 0 {
		problems = append(problems, "auth.anonymous_rate_limit must be positive")
	}
	if cfg.Auth.AnonymousRateLimit > 100 {
		problems = append(problems, "auth.anonymous_rate_limit must not exceed 100")
	}
	if cfg.Auth.PrivateRateLimit <= 0 {
		problems = append(problems, "auth.private_rate_limit must be positive")
	}
	if cfg.Auth.PrivateRateLimit > 100 {
		problems = append(problems, "auth.private_rate_limit must not exceed 100")
	}
	if cfg.Auth.RateLimitWindow <= 0 {
		problems = append(problems, "auth.rate_limit_window must be positive")
	}
	for _, proxy := range cfg.Auth.TrustedProxies {
		if _, _, err := net.ParseCIDR(proxy); err != nil {
			problems = append(problems, "auth.trusted_proxies must contain valid CIDR prefixes")
			break
		}
	}
	if strings.TrimSpace(cfg.Email.URL) == "" {
		problems = append(problems, "email.url is required")
	}
	if cfg.Email.Timeout <= 0 {
		problems = append(problems, "email.timeout must be positive")
	}
	if cfg.Email.FailureThreshold <= 0 {
		problems = append(problems, "email.failure_threshold must be positive")
	}
	if cfg.Email.ResetTimeout <= 0 {
		problems = append(problems, "email.reset_timeout must be positive")
	}
	switch strings.ToLower(cfg.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		problems = append(problems, "log.level must be one of debug, info, warn, error")
	}
	return errors.Join(stringsToErrors(problems)...)
}

func stringsToErrors(values []string) []error {
	errs := make([]error, 0, len(values))
	for _, value := range values {
		errs = append(errs, errors.New(value))
	}
	return errs
}
