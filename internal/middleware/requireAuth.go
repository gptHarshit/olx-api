package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gptHarshit/olx-api/internal/httpx"
)

const (
	authorization = "Authorization"
)

type AuthClaims struct {
	jwt.RegisteredClaims
}

func RequireAuth(logger *slog.Logger, secret string) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			log := logger.With("request_id", RequestIDFromContext(ctx))
			authHeader := r.Header.Get(authorization)
			if authHeader == "" {
				log.Error("no authorization header found")
				httpx.Error(w, "auth is required", http.StatusUnauthorized, httpx.CodeUnauthenticated)
				return
			}

			raw, ok := strings.CutPrefix(authHeader, "Bearer ")
			if !ok || raw == "" {
				log.Error("no jwt token found")
				httpx.Error(w, "auth is required", http.StatusUnauthorized, httpx.CodeUnauthenticated)
				return
			}

			var claims AuthClaims

			_, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {

				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, errors.New("unexpected signing methods")
				}
				return []byte(secret), nil
			}, jwt.WithValidMethods([]string{"HS256"}))

			if err != nil {
				log.Info("token Rejected", "err", err)
				httpx.Error(w, "token is invalid or expires", http.StatusUnauthorized, httpx.CodeUnauthenticated)
				return
			}

			userId, err := uuid.Parse(claims.Subject)
			if err != nil {
				log.Error("string to uuid failed", "err", err)
				httpx.Error(w, "token is invalid or expires", http.StatusUnauthorized, httpx.CodeUnauthenticated)
				return
			}

			ctxWithUserID := context.WithValue(ctx, userIdKey, userId)

			next.ServeHTTP(w, r.WithContext(ctxWithUserID))
		})
	}
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIdKey).(uuid.UUID)
	return id, ok
}
