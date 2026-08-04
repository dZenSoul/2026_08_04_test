package middleware

import (
	"net/http"
	"strings"

	"github.com/dzensoul/taskservice/internal/authctx"
	"github.com/dzensoul/taskservice/internal/handler"
	"github.com/dzensoul/taskservice/internal/service"
)

func Authenticate(tokens *service.TokenManager) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
				handler.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			userID, err := tokens.Verify(strings.TrimSpace(token))
			if err != nil {
				handler.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			next.ServeHTTP(w, r.WithContext(authctx.WithUserID(r.Context(), userID)))
		})
	}
}
