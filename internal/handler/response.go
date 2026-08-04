package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/dzensoul/taskservice/internal/domain"
)

const (
	ContentTypeHeader = "Content-Type"
	RequestIDHeader   = "X-Request-ID"
)

type SuccessResponse struct {
	Data any      `json:"data"`
	Meta Metadata `json:"meta"`
}

type Metadata struct {
	RequestID string `json:"request_id"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
	Meta  Metadata  `json:"meta"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteSuccess(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, SuccessResponse{Data: data, Meta: Metadata{RequestID: w.Header().Get(RequestIDHeader)}})
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorResponse{
		Error: ErrorBody{Code: code, Message: message},
		Meta:  Metadata{RequestID: w.Header().Get(RequestIDHeader)},
	})
}

// WriteDomainError maps transport-independent errors to stable HTTP responses.
func WriteDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrValidation):
		WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, domain.ErrUnauthorized):
		WriteError(w, http.StatusUnauthorized, "unauthorized", domain.ErrUnauthorized.Error())
	case errors.Is(err, domain.ErrForbidden):
		WriteError(w, http.StatusForbidden, "forbidden", domain.ErrForbidden.Error())
	case errors.Is(err, domain.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", domain.ErrNotFound.Error())
	case errors.Is(err, domain.ErrConflict):
		WriteError(w, http.StatusConflict, "conflict", domain.ErrConflict.Error())
	default:
		WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set(ContentTypeHeader, "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type Router struct {
	mux       *http.ServeMux
	readiness map[string]HealthChecker
}

type HealthChecker interface {
	Ping(ctx context.Context) error
}

func NewRouter(checkers ...map[string]HealthChecker) http.Handler {
	return newRouter(AuthEndpoints{}, TeamEndpoints{}, TaskEndpoints{}, ReportEndpoints{}, checkers...)
}

func NewRouterWithAuth(endpoints AuthEndpoints, checkers ...map[string]HealthChecker) http.Handler {
	return newRouter(endpoints, TeamEndpoints{}, TaskEndpoints{}, ReportEndpoints{}, checkers...)
}

func NewRouterWithEndpoints(auth AuthEndpoints, teams TeamEndpoints, checkers ...map[string]HealthChecker) http.Handler {
	return newRouter(auth, teams, TaskEndpoints{}, ReportEndpoints{}, checkers...)
}

func NewRouterWithAllEndpoints(auth AuthEndpoints, teams TeamEndpoints, tasks TaskEndpoints, checkers ...map[string]HealthChecker) http.Handler {
	return newRouter(auth, teams, tasks, ReportEndpoints{}, checkers...)
}

func NewRouterWithReportEndpoints(auth AuthEndpoints, teams TeamEndpoints, tasks TaskEndpoints, reports ReportEndpoints, checkers ...map[string]HealthChecker) http.Handler {
	return newRouter(auth, teams, tasks, reports, checkers...)
}

func newRouter(endpoints AuthEndpoints, teams TeamEndpoints, tasks TaskEndpoints, reports ReportEndpoints, checkers ...map[string]HealthChecker) http.Handler {
	router := &Router{mux: http.NewServeMux(), readiness: map[string]HealthChecker{}}
	if len(checkers) > 0 {
		router.readiness = checkers[0]
	}
	router.mux.HandleFunc("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
			return
		}
		router.liveness(w, r)
	})
	router.mux.HandleFunc("/api/v1/health/live", router.getOnly(router.liveness))
	router.mux.HandleFunc("/api/v1/health/ready", router.getOnly(router.ready))
	router.mux.HandleFunc("/livez", router.getOnly(router.liveness))
	router.mux.HandleFunc("/readyz", router.getOnly(router.ready))
	if endpoints.Register != nil {
		router.mux.Handle("/api/v1/register", endpoints.Register)
	}
	if endpoints.Login != nil {
		router.mux.Handle("/api/v1/login", endpoints.Login)
	}
	if endpoints.Me != nil {
		router.mux.Handle("/api/v1/me", endpoints.Me)
	}
	if teams.Collection != nil {
		router.mux.Handle("/api/v1/teams", teams.Collection)
	}
	if teams.Invitation != nil {
		router.mux.Handle("/api/v1/teams/", teams.Invitation)
	}
	if tasks.Collection != nil {
		router.mux.Handle("/api/v1/tasks", tasks.Collection)
	}
	if tasks.Item != nil {
		router.mux.Handle("/api/v1/tasks/", tasks.Item)
	}
	if reports.Collection != nil {
		router.mux.Handle("/api/v1/reports/", reports.Collection)
	}
	router.mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
	})
	return router
}

func (router *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/livez" || r.URL.Path == "/readyz" {
		router.mux.ServeHTTP(w, r)
		return
	}
	if r.URL.Path == "/api/v1" || r.URL.Path == "/api/v1/" {
		WriteSuccess(w, http.StatusOK, map[string]string{"service": "taskservice"})
		return
	}
	if len(r.URL.Path) < len("/api/v1/") || r.URL.Path[:len("/api/v1/")] != "/api/v1/" {
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
		return
	}
	router.mux.ServeHTTP(w, r)
}

func (router *Router) getOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
			return
		}
		next(w, r)
	}
}

func (router *Router) liveness(w http.ResponseWriter, _ *http.Request) {
	WriteSuccess(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (router *Router) ready(w http.ResponseWriter, r *http.Request) {
	for name, checker := range router.readiness {
		if err := checker.Ping(r.Context()); err != nil {
			WriteError(w, http.StatusServiceUnavailable, "not_ready", name+" is unavailable")
			return
		}
	}
	WriteSuccess(w, http.StatusOK, map[string]string{"status": "ready"})
}
