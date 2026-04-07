package middleware

import (
	"net/http"

	"github.com/swingscore/swing-score-api/internal/authctx"
	"github.com/swingscore/swing-score-api/internal/authtoken"
)

// JWTAuth requires a valid Bearer JWT signed with secret. Sets user id on request context.
func JWTAuth(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := authtoken.ParseFromRequest(r, secret)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
				return
			}
			next.ServeHTTP(w, r.WithContext(authctx.WithUserID(r.Context(), userID)))
		})
	}
}
