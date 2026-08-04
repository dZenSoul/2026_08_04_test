package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

func TestHTTPEmailSenderTimeoutAndCircuitBreaker(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1); time.Sleep(40 * time.Millisecond) }))
	defer server.Close()
	sender, err := NewHTTPEmailSender(server.URL, 5*time.Millisecond, CircuitBreakerConfig{FailureThreshold: 2, ResetTimeout: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	wantCategories := []string{"timeout", "timeout", "circuit_open"}
	for i := 0; i < 3; i++ {
		if err := sender.SendTeamInvitation(context.Background(), "a@example.com", "Core"); !errors.Is(err, domain.ErrEmailUnavailable) {
			t.Fatalf("call %d error = %v", i, err)
		} else if category := EmailFailureCategory(err); category != wantCategories[i] {
			t.Fatalf("call %d category = %q, want %q", i, category, wantCategories[i])
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("HTTP calls = %d, want 2; third call must be rejected by open circuit", calls.Load())
	}
}

func TestHTTPEmailSenderCategorizesHTTPStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	sender, err := NewHTTPEmailSender(server.URL, time.Second, CircuitBreakerConfig{FailureThreshold: 2, ResetTimeout: time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	err = sender.SendTeamInvitation(context.Background(), "a@example.com", "Core")
	if !errors.Is(err, domain.ErrEmailUnavailable) || EmailFailureCategory(err) != "http_status" {
		t.Fatalf("error = %v, category = %q", err, EmailFailureCategory(err))
	}
}

func TestHTTPEmailSenderClosesCircuitAfterReset(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	sender, _ := NewHTTPEmailSender(server.URL, time.Second, CircuitBreakerConfig{FailureThreshold: 1, ResetTimeout: time.Minute})
	now := time.Now()
	sender.now = func() time.Time { return now }
	sender.recordFailure()
	if !errors.Is(sender.SendTeamInvitation(context.Background(), "a@example.com", "Core"), domain.ErrEmailUnavailable) {
		t.Fatal("open circuit allowed a call")
	}
	now = now.Add(time.Minute)
	if err := sender.SendTeamInvitation(context.Background(), "a@example.com", "Core"); err != nil {
		t.Fatalf("half-open probe failed: %v", err)
	}
}
