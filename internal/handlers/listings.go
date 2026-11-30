package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/jobs"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/gptHarshit/olx-api/internal/storage"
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

type ImageRow struct {
	ID        uuid.UUID
	ObjectKey string
	Position  int16
}

type ListingHandler struct {
	db      *sql.DB
	logger  *slog.Logger
	storage *storage.Client
}

func NewListingHandler(db *sql.DB, logger *slog.Logger, storage *storage.Client) *ListingHandler {
	return &ListingHandler{
		db:      db,
		logger:  logger,
		storage: storage,
	}
}

func (lh ListingHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	lh.db.QueryContext(ctx, `SELECT pg_sleep(10) FROM listings LIMIT 1`)

	rows, err := lh.db.QueryContext(ctx,
		`SELECT l.id, l.title, l.description, l.price, 
	            l.city, l.created_at, l.user_id, i.id AS image_id, i.object_key, i.position
				FROM listings l
				LEFT JOIN images i ON i.listing_id = l.id
				WHERE l.id IN (SELECT id FROM listings ORDER BY created_at DESC LIMIT 100)
				ORDER BY created_at DESC, i.position`)

	if err != nil {
		lh.logger.Error("listing query error", "err", err)
		httpx.Error(w, "Failed to fetch listings", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	defer rows.Close()

	listings, err := lh.collapse(rows)
	if err != nil {
		lh.logger.Error("collpase listings failed", "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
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
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	userID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		lh.logger.Error("no userid found in context", "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}
	var req CreateListingRequest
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

	listingID := uuid.New()

	sources := make([]jobs.ImageSource, 0, len(req.ImageKeys))
	// stores image uuid with it's extension
	imageKeys := make([]string, 0, len(req.ImageKeys))

	for _, key := range req.ImageKeys {
		imageID, _, err := ParseUploadKeys(key, userID)
		if err != nil {
			lh.logger.Error("failed to parse image key", "err", err, "request_id", requestId)
			httpx.Error(w, "invalid image keys", http.StatusBadRequest, httpx.CodeMalformedJSON)
			return
		}

		imageKeys = append(imageKeys, mintImageKey(imageID))
		sources = append(sources, jobs.ImageSource{
			UploadKey: key,
			ObjectKey: mintFinalObjectKey(listingID, imageID),
		})
	}

	for _, s := range sources {
		contentLength, contentType, err := lh.storage.Head(ctx, s.UploadKey)

		if errors.Is(err, storage.ErrNotFound) {
			lh.logger.Error("failed to found the object at object key", "err", err, "request_id", requestId)
			httpx.ValidationError(w, "no object found at object key", http.StatusBadGateway, httpx.CodeMalformedJSON, "image_keys")
			return
		}

		if err != nil {
			lh.logger.Error("failed to found the object at object key", "err", err, "request_id", requestId)
			httpx.ValidationError(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError, "image_keys")
			return
		}

		if contentLength <= 0 || contentLength > maxImageSizeAllowed {
			lh.logger.Error("Image length is more then the Max Image Size", "err", err, "request_id", requestId)
			httpx.ValidationError(w, "uploaded object size voilet the size limit", http.StatusBadRequest, httpx.CodeMalformedJSON, "image_keys")
			return
		}

		_, ok := allowedImageType[contentType]
		if !ok {
			lh.logger.Error("Image type is other then the allowed type", "err", err, "request_id", requestId)
			httpx.ValidationError(w, "uploaded object has an unsupported content type ", http.StatusBadRequest, httpx.CodeMalformedJSON, "image_keys")
			return
		}
	}

	tx, err := lh.db.BeginTx(ctx, nil)
	if err != nil {
		lh.logger.Error("BeginTX fialed to start", "err", err, "request_id", requestId)
		httpx.Error(w, "something went wrong ", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	defer func() {
		_ = tx.Rollback()
	}()

	row := tx.QueryRowContext(ctx, `INSERT INTO listings (id, user_id, title, description, price, city) 
	VALUES ($1, $2, $3, $4, $5, $6) 
	RETURNING id,title,status, created_at`,
		listingID, userID, req.Title, req.Description, req.Price, req.City)

	var out CreateListingResponse
	if err := row.Scan(&out.ID, &out.Title, &out.Status, &out.CreatedAt); err != nil {
		lh.logger.Error("listing create insert error", "err", err, "request_id", requestId)
		httpx.Error(w, "internal error", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	for i, imageKey := range imageKeys {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO images (listing_id, object_key, position) VALUES ($1,$2,$3)`,
			listingID, imageKey, int16(i))
		if err != nil {
			lh.logger.Error("Imserting image failed, tx.ExecContext", "err", err, "request_id", requestId)
			httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
			return
		}
	}

	payload, err := json.Marshal(jobs.ProcessImagePayload{
		ListingID: listingID,
		Sources:   sources,
	})
	if err != nil {
		lh.logger.Error("json.Marshal failed", "err", err, "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO jobs (kind,payload) VALUES ($1,$2)`,
		jobs.KindProcessListingImage, payload)
	if err != nil {
		lh.logger.Error("Imserting jobs failed, tx.ExecContext", "err", err, "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	if err := tx.Commit(); err != nil {
		lh.logger.Error("tx.Commit(), commit failed", "err", err, "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	lh.logger.Info("listings created successfully", "listing_id", listingID,
		"user_id", userID, "request_id", requestId)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	_ = json.NewEncoder(w).Encode(out)
}

func (lh ListingHandler) collapse(rows *sql.Rows) ([]GetListingResponse, error) {

	listings := []GetListingResponse{}
	images := make(map[string][]ImageRow)
	seen := make(map[string]struct{})
	for rows.Next() {
		var l GetListingResponse
		var imgID uuid.NullUUID
		var objKey sql.NullString
		var position sql.NullInt16

		if err := rows.Scan(&l.ID, &l.Title, &l.Description,
			&l.Price, &l.City, &l.CreatedAt, &l.UserID,
			&imgID, &objKey, &position); err != nil {
			lh.logger.Error("rows scan error", "err", err)
			return nil, err
		}

		if _, ok := seen[l.ID]; !ok {
			seen[l.ID] = struct{}{}
			listings = append(listings, l)
		}

		if imgID.Valid && objKey.Valid && position.Valid {
			row := ImageRow{
				ID:        imgID.UUID,
				ObjectKey: objKey.String,
				Position:  position.Int16,
			}
			images[l.ID] = append(images[l.ID], row)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range listings {
		listings[i].Images = lh.toImageResponse(images[listings[i].ID])
	}
	return listings, nil
}

func (lh ListingHandler) toImageResponse(imgRows []ImageRow) []ImageResponse {
	out := make([]ImageResponse, 0, len(imgRows))

	for _, img := range imgRows {
		out = append(out, ImageResponse{
			ID:        img.ID.String(),
			ObjectKey: img.ObjectKey,
			Position:  img.Position,
		})
	}
	return out
}
