package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/dzensoul/taskservice/internal/authctx"
	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/service"
)

const maxAuthBodyBytes = 16 << 10

type AuthEndpoints struct {
	Register http.Handler
	Login    http.Handler
	Me       http.Handler
}

type authHandler struct {
	service *service.AuthService
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type tokenResponse struct {
	Token     string `json:"token"`
	TokenType string `json:"token_type"`
}

type userResponse struct {
	ID    uint64 `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

func NewAuthEndpoints(authService *service.AuthService) AuthEndpoints {
	h := &authHandler{service: authService}
	return AuthEndpoints{
		Register: http.HandlerFunc(h.register),
		Login:    http.HandlerFunc(h.login),
		Me:       http.HandlerFunc(h.me),
	}
}

func (h *authHandler) register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var request registerRequest
	if err := decodeRequest(w, r, &request); err != nil {
		WriteError(w, http.StatusBadRequest, "validation_error", "invalid request body")
		return
	}
	user, err := h.service.Register(r.Context(), service.RegisterInput{
		Email: request.Email, Password: request.Password, Name: request.Name,
	})
	if err != nil {
		WriteDomainError(w, err)
		return
	}
	WriteSuccess(w, http.StatusCreated, userResponse{ID: user.ID, Email: user.Email, Name: user.Name})
}

func (h *authHandler) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var request loginRequest
	if err := decodeRequest(w, r, &request); err != nil {
		WriteError(w, http.StatusBadRequest, "validation_error", "invalid request body")
		return
	}
	token, err := h.service.Login(r.Context(), request.Email, request.Password)
	if err != nil {
		WriteDomainError(w, err)
		return
	}
	WriteSuccess(w, http.StatusOK, tokenResponse{Token: token, TokenType: "Bearer"})
}

func (h *authHandler) me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	userID, ok := authctx.UserID(r.Context())
	if !ok {
		WriteDomainError(w, domain.ErrUnauthorized)
		return
	}
	user, err := h.service.User(r.Context(), userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			WriteDomainError(w, domain.ErrUnauthorized)
			return
		}
		WriteDomainError(w, err)
		return
	}
	WriteSuccess(w, http.StatusOK, userResponse{ID: user.ID, Email: user.Email, Name: user.Name})
}

func decodeRequest(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}
