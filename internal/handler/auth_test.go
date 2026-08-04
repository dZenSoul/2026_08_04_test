package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/service"
)

type authTestUsers struct {
	user *domain.User
}

func (r *authTestUsers) Create(_ context.Context, user *domain.User) error {
	if r.user != nil {
		return domain.ErrConflict
	}
	copy := *user
	copy.ID = 1
	*user = copy
	r.user = &copy
	return nil
}

func (r *authTestUsers) FindByEmail(_ context.Context, email string) (domain.User, error) {
	if r.user == nil || r.user.Email != email {
		return domain.User{}, domain.ErrNotFound
	}
	return *r.user, nil
}

func (r *authTestUsers) FindByID(_ context.Context, id uint64) (domain.User, error) {
	if r.user == nil || r.user.ID != id {
		return domain.User{}, domain.ErrNotFound
	}
	return *r.user, nil
}

func newAuthTestRouter(t *testing.T) http.Handler {
	t.Helper()
	tokens, err := service.NewTokenManager("test-secret-that-is-longer-than-32-bytes", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return NewRouterWithAuth(NewAuthEndpoints(service.NewAuthService(&authTestUsers{}, tokens)))
}

func TestAuthEndpointsRegisterAndLogin(t *testing.T) {
	router := newAuthTestRouter(t)
	registerBody := `{"email":"user@example.com","password":"correct horse","name":"Alice"}`
	registered := httptest.NewRecorder()
	router.ServeHTTP(registered, httptest.NewRequest(http.MethodPost, "/api/v1/register", strings.NewReader(registerBody)))
	if registered.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", registered.Code, registered.Body.String())
	}
	if strings.Contains(registered.Body.String(), "correct horse") || strings.Contains(registered.Body.String(), "password") {
		t.Fatalf("registration response leaked password material: %s", registered.Body.String())
	}

	loginBody := `{"email":"user@example.com","password":"correct horse"}`
	loggedIn := httptest.NewRecorder()
	router.ServeHTTP(loggedIn, httptest.NewRequest(http.MethodPost, "/api/v1/login", bytes.NewBufferString(loginBody)))
	if loggedIn.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", loggedIn.Code, loggedIn.Body.String())
	}
	var response struct {
		Data struct {
			Token     string `json:"token"`
			TokenType string `json:"token_type"`
		} `json:"data"`
	}
	if err := json.NewDecoder(loggedIn.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.Data.Token == "" || response.Data.TokenType != "Bearer" {
		t.Fatalf("unexpected token response: %+v", response.Data)
	}
}

func TestAuthEndpointsReturnConflictAndUniformLoginError(t *testing.T) {
	router := newAuthTestRouter(t)
	registerBody := `{"email":"user@example.com","password":"correct horse","name":"Alice"}`
	for attempt, want := range []int{http.StatusCreated, http.StatusConflict} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/register", strings.NewReader(registerBody)))
		if response.Code != want {
			t.Fatalf("register attempt %d status = %d, want %d", attempt+1, response.Code, want)
		}
	}
	bodies := []string{
		`{"email":"missing@example.com","password":"correct horse"}`,
		`{"email":"user@example.com","password":"wrong password"}`,
	}
	for _, body := range bodies {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(body)))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), `"message":"authentication required"`) {
			t.Errorf("login failure response = %d %s", response.Code, response.Body.String())
		}
	}
}
