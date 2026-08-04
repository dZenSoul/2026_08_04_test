package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/authctx"
	"github.com/dzensoul/taskservice/internal/service"
)

func TestAuthenticateProtectsEndpointAndAddsUserID(t *testing.T) {
	tokens, _ := service.NewTokenManager("test-secret-that-is-longer-than-32-bytes", time.Minute)
	token, _ := tokens.Issue(99)
	endpoint := Authenticate(tokens)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := authctx.UserID(r.Context())
		if !ok || id != 99 {
			t.Fatalf("context user = %d, %v", id, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	missing := httptest.NewRecorder()
	endpoint.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", missing.Code)
	}

	valid := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	endpoint.ServeHTTP(valid, request)
	if valid.Code != http.StatusNoContent {
		t.Fatalf("valid token status = %d", valid.Code)
	}
}

func TestRateLimiterRejectsRequestsOverLimit(t *testing.T) {
	limiter := NewRateLimiter(1, time.Minute)
	endpoint := limiter.ByIP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/login", nil)
	request.RemoteAddr = "192.0.2.1:1234"
	endpoint.ServeHTTP(httptest.NewRecorder(), request)
	response := httptest.NewRecorder()
	endpoint.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", response.Code)
	}
}
