package middleware

import (
	"net/http"

	"github.com/dzensoul/taskservice/internal/handler"
)

// LimitRequestBody applies one upper bound before endpoint-specific decoders.
func LimitRequestBody(limit int64) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > limit {
				handler.WriteError(w, http.StatusRequestEntityTooLarge, "request_too_large", "request body is too large")
				return
			}
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}
