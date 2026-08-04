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
log:
  level: info
`

func TestLoadAndEnvironmentOverride(t *testing.T) {
	path := writeConfig(t, validYAML)
	t.Setenv("APP_SERVER_ADDRESS", ":9090")
	t.Setenv("APP_SERVER_READ_TIMEOUT", "12s")
	t.Setenv("APP_LOG_LEVEL", "debug")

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
