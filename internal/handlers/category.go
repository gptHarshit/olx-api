package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/jackc/pgx/v5/pgconn"
)

type CategoryHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewCategpryHandler(db *sql.DB, logger *slog.Logger) *CategoryHandler {
	return &CategoryHandler{
		db:     db,
		logger: logger,
	}
}

func (ch *CategoryHandler) Add(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)

	var req AddCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ch.logger.Error("category create decode error", "err", err, "request_id", requestId)
		httpx.Error(w, "Malformed JSON", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	if err := req.Validate(); err != nil {
		ch.logger.Error("req:Validate error in Add category", "err", err)
		httpx.Error(w, "invalid request", http.StatusUnprocessableEntity, httpx.CodeValidationFailed)
		return
	}

	row := ch.db.QueryRowContext(ctx,
		`INSERT INTO categories (name, slug) VALUES ($1,$2) RETURNING Id,name,slug,created_at`, req.Name, req.Slug)

	var cres AddCategoryResponse
	if err := row.Scan(&cres.ID, &cres.Name, &cres.Slug, &cres.CreatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			ch.logger.Error("category row scan error", "err", err.Error())
			httpx.Error(w, "category name or slug already exists", http.StatusConflict, httpx.CodeConflict)
			return
		}
		ch.logger.Error("category row scan error", "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	ch.logger.Info("category created successfully")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	_ = json.NewEncoder(w).Encode(cres)

}

func (ch *CategoryHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := middleware.RequestIDFromContext(ctx)

	rows, err := ch.db.QueryContext(ctx, `SELECT id,name,slug,created_at FROM categories ORDER BY name`)
	if err != nil {
		ch.logger.Error("category row fetching error", "err", err, "requestID", requestID)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	defer rows.Close()

	categoriesList := []GetCategoryResponse{}

	for rows.Next() {
		var ctg GetCategoryResponse
		err := rows.Scan(&ctg.ID, &ctg.Name, &ctg.Slug, &ctg.CreatedAt)
		if err != nil {
			ch.logger.Error("category row scan error", "err", err)
			httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
			return
		}
		categoriesList = append(categoriesList, ctg)
	}

	if err := rows.Err(); err != nil {
		ch.logger.Error("category row scan error", "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(categoriesList)
}
