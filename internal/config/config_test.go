package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const validYAML = `
server:
  address: ":8080"
  read_timeout: 5s
  write_timeout: 10s
  idle_timeout: 1m
  shutdown_timeout: 8s
  max_request_body_bytes: 1048576
mysql:
  dsn: "user:pass@tcp(localhost:3306)/tasks?timeout=5s"
  max_open_conns: 25
  max_idle_conns: 10
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
  ping_timeout: 3s
redis:
  address: "localhost:6379"
  database: 0
  dial_timeout: 5s
  read_timeout: 3s
  write_timeout: 3s
  ping_timeout: 3s
auth:
  jwt_secret: "a-test-secret-with-at-least-32-bytes"
  token_ttl: 15m
  anonymous_rate_limit: 100
  private_rate_limit: 100
  rate_limit_window: 1m
  trusted_proxies: ["127.0.0.0/8"]
email:
  url: "http://localhost:8090/send"
  timeout: 2s
  failure_threshold: 3
  reset_timeout: 30s
log:
  level: info
`

func TestLoadAndEnvironmentOverride(t *testing.T) {
	path := writeConfig(t, validYAML)
	t.Setenv("APP_SERVER_ADDRESS", ":9090")
	t.Setenv("APP_SERVER_READ_TIMEOUT", "12s")
	t.Setenv("APP_LOG_LEVEL", "debug")
	t.Setenv("APP_MYSQL_MAX_OPEN_CONNS", "50")
	t.Setenv("APP_REDIS_DATABASE", "2")
	t.Setenv("APP_AUTH_TOKEN_TTL", "30m")
	t.Setenv("APP_SERVER_MAX_REQUEST_BODY_BYTES", "2048")
	t.Setenv("APP_AUTH_TRUSTED_PROXIES", "10.0.0.0/8, 192.0.2.1/32")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Server.Address != ":9090" {
		t.Errorf("address = %q, want :9090", cfg.Server.Address)
	}
	if cfg.Server.ReadTimeout != 12*time.Second {
		t.Errorf("read timeout = %v, want 12s", cfg.Server.ReadTimeout)
	}
	if cfg.Log.Level != "debug" {
		t.Errorf("log level = %q, want debug", cfg.Log.Level)
	}
	if cfg.MySQL.MaxOpenConns != 50 || cfg.Redis.Database != 2 {
		t.Errorf("storage environment overrides were not applied: mysql=%d redis=%d", cfg.MySQL.MaxOpenConns, cfg.Redis.Database)
	}
	if cfg.Auth.TokenTTL != 30*time.Minute {
		t.Errorf("auth token TTL = %v, want 30m", cfg.Auth.TokenTTL)
	}
	if cfg.Server.MaxRequestBodyBytes != 2048 || len(cfg.Auth.TrustedProxies) != 2 {
		t.Errorf("operations overrides were not applied: body=%d proxies=%v", cfg.Server.MaxRequestBodyBytes, cfg.Auth.TrustedProxies)
	}
	if cfg.Redis.CacheTTL != 5*time.Minute || cfg.Redis.OperationTimeout != 500*time.Millisecond {
		t.Errorf("cache defaults = %v/%v, want 5m/500ms", cfg.Redis.CacheTTL, cfg.Redis.OperationTimeout)
	}
}

func TestLoadRejectsUnsafeAuthenticationConfig(t *testing.T) {
	path := writeConfig(t, strings.Replace(validYAML, `jwt_secret: "a-test-secret-with-at-least-32-bytes"`, `jwt_secret: "short"`, 1))

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "auth.jwt_secret must be at least 32 characters") {
		t.Fatalf("Load() error = %v, want JWT secret error", err)
	}
}

func TestLoadRejectsMissingRequiredAddress(t *testing.T) {
	path := writeConfig(t, strings.Replace(validYAML, `address: ":8080"`, `address: ""`, 1))

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "server.address is required") {
		t.Fatalf("Load() error = %v, want required-address error", err)
	}
}

func TestLoadRejectsInvalidEnvironmentDuration(t *testing.T) {
	path := writeConfig(t, validYAML)
	t.Setenv("APP_SERVER_IDLE_TIMEOUT", "tomorrow")

	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "server.idle_timeout must be positive") {
		t.Fatalf("Load() error = %v, want idle-timeout error", err)
	}
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
