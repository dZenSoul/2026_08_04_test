package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/handler"
	"github.com/dzensoul/taskservice/internal/observability"
)

func TestRequestIDAppearsInHeaderBodyAndLog(t *testing.T) {
	var logOutput bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logOutput, nil))
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		handler.WriteSuccess(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	application := Chain(endpoint, RequestID, AccessLog(logger))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	recorder := httptest.NewRecorder()

	application.ServeHTTP(recorder, request)

	requestID := recorder.Header().Get(handler.RequestIDHeader)
	if requestID == "" {
		t.Fatal("response has no request ID")
	}
	var body handler.SuccessResponse
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Meta.RequestID != requestID {
		t.Errorf("body request ID = %q, header = %q", body.Meta.RequestID, requestID)
	}
	if !strings.Contains(logOutput.String(), requestID) {
		t.Errorf("access log does not contain request ID: %s", logOutput.String())
	}
}

func TestRecoveryReturnsSafeJSONError(t *testing.T) {
	var logOutput bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logOutput, nil))
	panicking := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("secret stack detail")
	})
	application := Chain(panicking, RequestID, Recovery(logger))
	recorder := httptest.NewRecorder()

	application.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/panic", nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "secret stack detail") || strings.Contains(recorder.Body.String(), "goroutine") {
		t.Errorf("response leaked panic details: %s", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"code":"internal_error"`) {
		t.Errorf("unexpected response: %s", recorder.Body.String())
	}
}

func TestDependencyFailuresLogsSanitizedMySQLErrorAndKeepsPublicResponse(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	endpoint := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		handler.WriteDomainError(w, errors.New("SELECT password_hash FROM users via mysql://root:secret@db"))
	})
	application := Chain(endpoint, RequestID, DependencyFailures(observability.NewLoggerDependencyObserver(logger)))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/42", nil)
	request.Header.Set(handler.RequestIDHeader, "request-500")
	response := httptest.NewRecorder()

	application.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), `"code":"internal_error"`) {
		t.Fatalf("unsafe public response: %d %s", response.Code, response.Body.String())
	}
	logRecord := output.String()
	for _, required := range []string{"request-500", `"dependency":"mysql"`, `"operation":"GET /api/v1/tasks/{id}"`, `"category":"operational_error"`} {
		if !strings.Contains(logRecord, required) {
			t.Errorf("log does not contain %q: %s", required, logRecord)
		}
	}
	for _, secret := range []string{"SELECT", "password_hash", "root:secret", "mysql://"} {
		if strings.Contains(logRecord, secret) {
			t.Errorf("log contains sensitive value %q: %s", secret, logRecord)
		}
	}
}
