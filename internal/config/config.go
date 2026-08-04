// Package config loads and validates application configuration.
package config

import (
	"errors"
	"fmt"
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
	Log    LogConfig    `yaml:"log"`
}

type ServerConfig struct {
	Address         string        `yaml:"address"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	IdleTimeout     time.Duration `yaml:"idle_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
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
	Address      string        `yaml:"address"`
	Password     string        `yaml:"password"`
	Database     int           `yaml:"database"`
	DialTimeout  time.Duration `yaml:"dial_timeout"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
	PingTimeout  time.Duration `yaml:"ping_timeout"`
}

// Load reads a YAML file and then applies APP_* environment overrides.
func Load(path string) (Config, error) {
	var cfg Config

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
