package middleware

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gptHarshit/olx-api/internal/httpx"
)

const (
	ADMIN = "admin"
)

func RequireAdmin(logger *slog.Logger, db *sql.DB) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			userID, ok := UserIDFromContext(ctx)
			if !ok {
				logger.Error("no userid found in context")
				httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
				return
			}
			var userRole string
			if err := db.QueryRowContext(ctx, `SELECT role FROM users WHERE id = $1`,
				userID).Scan(&userRole); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					logger.Error("RequireAdmin middleware error", "err", err)
					httpx.Error(w, "admin access required", http.StatusUnauthorized, httpx.CodeUnauthenticated)
					return
				}
				logger.Error("RequireAdmin middleware error", "err", err)
				httpx.Error(w, "somwthing went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
				return
			}

			if userRole != ADMIN {
				logger.Error("RequireAdmin middleware error")
				httpx.Error(w, "user not valid", http.StatusForbidden, httpx.CodeForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
