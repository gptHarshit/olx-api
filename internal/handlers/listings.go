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
)

type listing struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Price       int64     `json:"price"`
	City        string    `json:"city"`
	UserID      uuid.UUID `json:"user_id"`
	CreatedAt   string    `json:"created_at"`
}

type ListingHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewListingHandler(db *sql.DB, logger *slog.Logger) *ListingHandler {
	return &ListingHandler{
		db:     db,
		logger: logger,
	}
}

func (lh ListingHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := lh.db.QueryContext(ctx, `SELECT id, title, description, price, city, created_at
				FROM listings 
				ORDER BY created_at DESC
				LIMIT 100`)

	if err != nil {
		lh.logger.Error("listing query error", "err", err)
		httpx.Error(w, "Failed to fetch listings", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	defer rows.Close()
	listings := []listing{}

	for rows.Next() {
		var l listing
		if err := rows.Scan(&l.ID, &l.Title, &l.Description, &l.Price, &l.City, &l.CreatedAt); err != nil {
			lh.logger.Error("rows scan error", "err", err)
			httpx.Error(w, "internal error", http.StatusInternalServerError, httpx.CodeInternalError)
			return
		}
		listings = append(listings, l)
	}
	lh.logger.Info("listing query success", "count", len(listings))

	if err := rows.Err(); err != nil {
		lh.logger.Error("listing query error", "err", err)
		httpx.Error(w, "internal error", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(listings)

}

func (lh ListingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	userID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		lh.logger.Error("no userid found in context", "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}
	_, err := lh.db.ExecContext(ctx, `DELETE FROM listings WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		lh.logger.Error("delete failed", "request_id", requestId, "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		// http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (lh ListingHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateListingRequest
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	userID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		lh.logger.Error("no userid found in context", "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		lh.logger.Error("listing create decode error", "err", err, "request_id", requestId)
		httpx.Error(w, "Malformed JSON", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	if err := req.Validate(); err != nil {
		var verr *ValidationError
		errors.As(err, &verr)
		httpx.ValidationError(w, err.Error(), http.StatusUnprocessableEntity, httpx.CodeMalformedJSON, verr.Field)
		return
	}

	row := lh.db.QueryRowContext(ctx, `INSERT INTO listings (user_id, title, description, price, city) VALUES ($1, $2, $3, $4, $5) RETURNING id,title, created_at`,
		userID, req.Title, req.Description, req.Price, req.City)

	var out CreateListingResponse
	if err := row.Scan(&out.ID, &out.Title, &out.CreatedAt); err != nil {
		lh.logger.Error("listing create insert error", "err", err, "request_id", requestId)
		httpx.Error(w, "internal error", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(out)
}
