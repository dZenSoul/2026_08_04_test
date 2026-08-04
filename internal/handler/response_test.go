package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/domain"
)

type checkerFunc func(context.Context) error

func (f checkerFunc) Ping(ctx context.Context) error { return f(ctx) }

func TestRouterHealthUsesVersionedPrefixAndEnvelope(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	recorder := httptest.NewRecorder()
	recorder.Header().Set(RequestIDHeader, "request-123")

	NewRouter().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	var response SuccessResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.Meta.RequestID != "request-123" {
		t.Errorf("request ID = %q, want request-123", response.Meta.RequestID)
	}
}

func TestRouterReturnsJSONForUnknownRoute(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/missing", nil)
	recorder := httptest.NewRecorder()

	NewRouter().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if got := recorder.Header().Get(ContentTypeHeader); got != "application/json; charset=utf-8" {
		t.Errorf("content type = %q", got)
	}
}

func TestLivenessDoesNotDependOnStorage(t *testing.T) {
	failing := checkerFunc(func(context.Context) error { return errors.New("connection refused at secret-host") })
	router := NewRouter(map[string]HealthChecker{"mysql": failing})

	live := httptest.NewRecorder()
	router.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil))
	if live.Code != http.StatusOK {
		t.Fatalf("liveness status = %d, want 200", live.Code)
	}

	ready := httptest.NewRecorder()
	router.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil))
	if ready.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness status = %d, want 503", ready.Code)
	}
	if strings.Contains(ready.Body.String(), "secret-host") {
		t.Fatalf("readiness leaked dependency error: %s", ready.Body.String())
	}
}

func TestDomainErrorMapping(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{fmtError(domain.ErrValidation), http.StatusBadRequest},
		{domain.ErrUnauthorized, http.StatusUnauthorized},
		{domain.ErrForbidden, http.StatusForbidden},
		{domain.ErrNotFound, http.StatusNotFound},
		{domain.ErrConflict, http.StatusConflict},
		{errors.New("database unavailable"), http.StatusInternalServerError},
	}
	for _, test := range tests {
		recorder := httptest.NewRecorder()
		WriteDomainError(recorder, test.err)
		if recorder.Code != test.want {
			t.Errorf("error %q: status = %d, want %d", test.err, recorder.Code, test.want)
		}
	}
}

func fmtError(parent error) error {
	return errors.Join(parent, errors.New("field is invalid"))
}
