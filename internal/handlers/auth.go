package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"golang.org/x/crypto/bcrypt"

	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/jackc/pgx/v5/pgconn"
)

type user struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Password  string `json:"password"`
	CreatedAt string `json:"created_at"`
}

type AuthHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewAuthHandler(db *sql.DB, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{
		db:     db,
		logger: logger,
	}
}

func (ah *AuthHandler) Signup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)

	var req SignupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ah.logger.Error("user create decode error", "err", err, "request_id", requestId)
		httpx.Error(w, "Invalid request", http.StatusBadRequest, httpx.CodeMalformedJSON)
	}
	ah.logger.Info(
		"signup request received",
		"password_length", len(req.Password),
	)
	if err := req.Validate(); err != nil {
		ah.logger.Error("user create validation error", "err", err, "request_id", requestId)
		httpx.Error(w, err.Error(), http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 10)
	if err != nil {
		ah.logger.Error("password hashed has been failed", "err", err, "requestId", requestId)
		httpx.Error(w, "Something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	row := ah.db.QueryRowContext(ctx, `INSERT INTO users (name, email, password) VALUES ($1, $2, $3) RETURNING id, created_at`, req.Name, req.Email, hash)
	var u user
	if err := row.Scan(&u.ID, &u.CreatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			ah.logger.Error("user already exists", "err", err, "requestId", requestId)
			httpx.Error(w, "user already exists", http.StatusConflict, httpx.CodeConflict)
			return
		}
		ah.logger.Error("user create scan error", "err", err, "request_id", requestId)
		httpx.Error(w, "Something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	out := SignupResponse{
		ID:        u.ID,
		CreatedAt: u.CreatedAt,
	}

	ah.logger.Info("user created successfully", "request_id", requestId, "user_id", out.ID)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	_ = json.NewEncoder(w).Encode(out)
}
