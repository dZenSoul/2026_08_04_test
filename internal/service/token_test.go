package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

func TestTokenIssueAndVerify(t *testing.T) {
	manager, err := NewTokenManager("test-secret-that-is-longer-than-32-bytes", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	manager.now = func() time.Time { return now }
	token, err := manager.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := manager.Verify(token); err != nil || id != 42 {
		t.Fatalf("Verify() = %d, %v", id, err)
	}
	parts := strings.Split(token, ".")
	var claims tokenClaims
	decoded, _ := rawBase64.DecodeString(parts[1])
	_ = json.Unmarshal(decoded, &claims)
	if claims.ExpiresAt-claims.IssuedAt != int64((15 * time.Minute).Seconds()) {
		t.Fatalf("token lifetime = %d seconds", claims.ExpiresAt-claims.IssuedAt)
	}
}

func TestTokenRejectsExpiredTamperedAndWrongKey(t *testing.T) {
	manager, _ := NewTokenManager("test-secret-that-is-longer-than-32-bytes", time.Minute)
	now := time.Unix(1_800_000_000, 0)
	manager.now = func() time.Time { return now }
	token, _ := manager.Issue(7)

	manager.now = func() time.Time { return now.Add(2 * time.Minute) }
	if _, err := manager.Verify(token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expired token error = %v", err)
	}
	manager.now = func() time.Time { return now }
	tampered := token[:len(token)-1] + "A"
	if _, err := manager.Verify(tampered); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("tampered token error = %v", err)
	}
	other, _ := NewTokenManager("different-secret-that-is-longer-than-32!!", time.Minute)
	other.now = func() time.Time { return now }
	if _, err := other.Verify(token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("wrong-key token error = %v", err)
	}
}

func TestTokenRejectsMissingRequiredClaims(t *testing.T) {
	manager, _ := NewTokenManager("test-secret-that-is-longer-than-32-bytes", time.Minute)
	header := rawBase64.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims := rawBase64.EncodeToString([]byte(`{"sub":"1"}`))
	unsigned := header + "." + claims
	token := unsigned + "." + rawBase64.EncodeToString(manager.sign(unsigned))
	if _, err := manager.Verify(token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("error = %v, want unauthorized", err)
	}
}

func TestTokenManagerValidatesConfiguration(t *testing.T) {
	if _, err := NewTokenManager("short", time.Minute); err == nil {
		t.Fatal("short secret was accepted")
	}
	if _, err := NewTokenManager(strings.Repeat("x", 32), 0); err == nil {
		t.Fatal("zero TTL was accepted")
	}
}
