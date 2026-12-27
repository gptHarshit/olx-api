package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gptHarshit/olx-api/internal/config"
	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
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
	cfg    config.Config
}

var dummyHash string = "jbfhdsbyfbewruyfewiufbiusdbvi"

func NewAuthHandler(db *sql.DB, logger *slog.Logger, cfg config.Config) *AuthHandler {
	return &AuthHandler{
		db:     db,
		logger: logger,
		cfg:    cfg,
	}
}

func (ah *AuthHandler) Signup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)

	var req SignupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ah.logger.Error("user create decode error", "err", err, "request_id", requestId)
		httpx.Error(w, "Invalid request", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}
	ah.logger.Info(
		"signup request received",
		"password_length", len(req.Password),
	)

	err := req.Validate()
	if err != nil {
		var verr *ValidationError
		ah.logger.Error("user create validation error", "err", err, "request_id", requestId)
		if errors.As(err, &verr) {
			httpx.ValidationError(w, err.Error(), http.StatusUnprocessableEntity, httpx.CodeValidationFailed, verr.Field)
			return
		}
		httpx.Error(w, err.Error(), http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 10)
	if err != nil {
		ah.logger.Error("password hashed has been failed", "err", err, "requestId", requestId)
		httpx.Error(w, "Something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	row := ah.db.QueryRowContext(ctx, `INSERT INTO users (name, email, password,phone) VALUES ($1, $2, $3, $4) RETURNING id, created_at`, req.Name, req.Email, hash, req.Phone)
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

func (ah *AuthHandler) Signin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	fmt.Printf("ID %s", requestId)
	var req SigninRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ah.logger.Error("failed to Decode the signin request", "err", err)
		httpx.Error(w, "invaid body", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	if err := req.Validate(); err != nil {
		var verr *ValidationError
		errors.As(err, &verr)
		ah.logger.Error("email is not valid", "err", err)
		httpx.ValidationError(w, err.Error(), http.StatusUnprocessableEntity, httpx.CodeValidationFailed, verr.Field)
		return
	}

	var u user
	row := ah.db.QueryRowContext(ctx, `SELECT id, email, password FROM users WHERE email = $1`, req.Email)
	err := row.Scan(&u.ID, &u.Email, &u.Password)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			ah.logger.Error("Email does not exist", "err", err)
		_:
			bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte(u.Password))
			httpx.Error(w, "email or password does not match", http.StatusUnauthorized, httpx.CodeUnauthenticated)
			return
		}
		ah.logger.Error("find Uswer by Email, failed", "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(req.Password)); err != nil {
		ah.logger.Warn("passwprd mismatched", "user_id", u.ID)
		httpx.Error(w, "email or password does not match", http.StatusUnauthorized, httpx.CodeUnauthenticated)
		return
	}
	tokenTTL := 24 * time.Hour
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   u.ID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(ah.cfg.JwtKey))

	if err != nil {
		ah.logger.Error("jwt signed failed", "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	out := SigninResponse{
		Token:     signed,
		ExpiresIn: int(tokenTTL.Seconds()),
	}

	ah.logger.Info("user Logged In Successfully", "request_id", requestId, "user_id", u.ID)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(out)
}

func (ah *AuthHandler) UserData(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	UserID, ok := middleware.UserIDFromContext(ctx)

	if !ok {
		ah.logger.Error("no userId found in context", "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	var user UserDataResponse
	row := ah.db.QueryRowContext(ctx, `SELECT name, email FROM users WHERE id = $1`, UserID)
	if err := row.Scan(&user.Name, &user.Email); err != nil {
		ah.logger.Error("Unable to fetch the user data", "user_id", UserID, "request_id", requestId, "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	out := UserDataResponse{
		Name:  user.Name,
		Email: user.Email,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(out)
}
