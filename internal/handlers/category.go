package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/jackc/pgx/v5/pgconn"
)

type CategoryHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewCategoryHandler(db *sql.DB, logger *slog.Logger) *CategoryHandler {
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
		ch.logger.Error("category create validation error", "err", err, "request_id", requestId)
		var verr *ValidationError
		if errors.As(err, &verr) {
			httpx.ValidationError(w, err.Error(), http.StatusUnprocessableEntity, httpx.CodeValidationFailed, verr.Field)
			return
		}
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

	rows, err := ch.db.QueryContext(ctx, `SELECT id,name,slug,created_at FROM categories ORDER BY lower(name)`)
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

func (ch *CategoryHandler) GetById(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := middleware.RequestIDFromContext(ctx)
	rawID := r.PathValue("id")
	categoryID, err := uuid.Parse(rawID)
	if err != nil {
		ch.logger.Error("invalid category id", "err", err, "category_id", rawID, "request_id", requestID)
		httpx.Error(w, "invalid category id", http.StatusBadRequest, httpx.CodeInvalidID)
		return
	}

	var categoryByIdResponse GetCategoryResponse
	if err := ch.db.QueryRowContext(ctx, `SELECT id ,name ,slug, created_at FROM categories WHERE id = $1`,
		categoryID).Scan(&categoryByIdResponse.ID, &categoryByIdResponse.Name,
		&categoryByIdResponse.Slug, &categoryByIdResponse.CreatedAt); err != nil {
		ch.logger.Error("Get Category by Id : Scan Error", "err", err, "requestID", requestID)
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Error(w, "category not found", http.StatusNotFound, httpx.CodeNotFound)
			return
		}
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(categoryByIdResponse)
}

func (ch *CategoryHandler) Update(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := middleware.RequestIDFromContext(ctx)
	log := ch.logger.With("request_id", requestID)

	rawID := r.PathValue("id")
	categoryID, err := uuid.Parse(rawID)
	if err != nil {
		log.Error("invalid category id", "err", err, "category_id", rawID)
		httpx.Error(w, "invalid category id", http.StatusBadRequest, httpx.CodeInvalidID)
		return
	}

	var req AddCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Error("category update decode error", "err", err)
		httpx.Error(w, "Malformed JSON", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	if err := req.Validate(); err != nil {
		log.Error("category update validation error", "err", err)
		var verr *ValidationError
		if errors.As(err, &verr) {
			httpx.ValidationError(w, err.Error(), http.StatusUnprocessableEntity, httpx.CodeValidationFailed, verr.Field)
			return
		}
		httpx.Error(w, "invalid request", http.StatusUnprocessableEntity, httpx.CodeValidationFailed)
		return
	}

	var out GetCategoryResponse
	err = ch.db.QueryRowContext(ctx,
		`UPDATE categories SET name = $1, slug = $2 WHERE id = $3
		RETURNING id, name, slug, created_at`,
		req.Name, req.Slug, categoryID).Scan(&out.ID, &out.Name, &out.Slug, &out.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Error(w, "category not found", http.StatusNotFound, httpx.CodeNotFound)
			return
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			httpx.Error(w, "category name or slug already exists", http.StatusConflict, httpx.CodeConflict)
			return
		}
		log.Error("category update failed", "err", err, "category_id", categoryID)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(out)
}

func (ch *CategoryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := middleware.RequestIDFromContext(ctx)
	log := ch.logger.With("request_id", requestID)

	rawID := r.PathValue("id")
	categoryID, err := uuid.Parse(rawID)
	if err != nil {
		log.Error("invalid category id", "err", err, "category_id", rawID)
		httpx.Error(w, "invalid category id", http.StatusBadRequest, httpx.CodeInvalidID)
		return
	}

	res, err := ch.db.ExecContext(ctx, `DELETE FROM categories WHERE id = $1`, categoryID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			httpx.Error(w, "category is in use by listings", http.StatusConflict, httpx.CodeConflict)
			return
		}
		log.Error("category delete failed", "err", err, "category_id", categoryID)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	n, err := res.RowsAffected()
	if err != nil {
		log.Error("rows affected failed", "err", err, "category_id", categoryID)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}
	if n == 0 {
		httpx.Error(w, "category not found", http.StatusNotFound, httpx.CodeNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
