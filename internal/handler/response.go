package handler

import (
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
	mux *http.ServeMux
}

func NewRouter() http.Handler {
	router := &Router{mux: http.NewServeMux()}
	router.mux.HandleFunc("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
			return
		}
		router.health(w, r)
	})
	router.mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
	})
	return router
}

func (router *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

func (router *Router) health(w http.ResponseWriter, _ *http.Request) {
	WriteSuccess(w, http.StatusOK, map[string]string{"status": "ok"})
}
