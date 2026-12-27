package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

type contextKey string

const userIDKey contextKey = "auth_user_id"

type TokenVerifier interface {
	VerifyAccessToken(token string) (uuid.UUID, error)
}

func RequireAuth(verifier TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHdr := r.Header.Get("Authorization")
			if authHdr == "" {
				writeUnAuthorized(w, "missing authorization header")
				return
			}

			schema, rawToken, found := strings.Cut(authHdr, " ")
			if !found || !strings.EqualFold(schema, "Bearer") || strings.TrimSpace(rawToken) == "" {
				writeUnAuthorized(w, "invliad authorization header format")
				return
			}

			userID, err := verifier.VerifyAccessToken(strings.TrimSpace(rawToken))
			if err != nil {
				slog.Warn("invalid access token", "error", err, "remote-ip", middleware.GetClientIP(r.Context()))
				writeUnAuthorized(w, "invalid access token")
				return
			}

			ctx := context.WithValue(r.Context(), userIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))

		})
	}
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey).(uuid.UUID)
	return id, ok
}

func writeUnAuthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error" : "}` + msg + `"}`))
}
