// Package config loads and validates application configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server ServerConfig `yaml:"server"`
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
