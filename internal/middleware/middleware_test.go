package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/handler"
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
