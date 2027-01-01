package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/jobs"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/gptHarshit/olx-api/internal/storage"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	defaultListingLimit = 20
	MaxListingLimit     = 100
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
	requestID := middleware.RequestIDFromContext(ctx)
	// lh.db.QueryContext(ctx, `SELECT pg_sleep(10) FROM listings LIMIT 1`)
	filters, err := parseListingsFilters(r.URL.Query())
	if err != nil {
		var verr *ValidationError
		if errors.As(err, &verr) {
			lh.logger.Error("parseListingsFilters: failed", "err", err)
			httpx.ValidationError(w, err.Error(), http.StatusBadRequest, httpx.CodeValidationFailed, verr.Field)
			return
		}
		httpx.ValidationError(w, err.Error(), http.StatusBadRequest, httpx.CodeValidationFailed, "")
		return
	}

	status := r.URL.Query().Get("status")
	if status != "" && status != statusReady {
		lh.logger.Info("public listings: status not allowed", "status", status, "request_id", requestID)
		httpx.ValidationError(w, "status: must be ready", http.StatusBadRequest, httpx.CodeValidationFailed, "status")
		return
	}

	lh.writeListingsPage(w, r, filters)

}

func (lh ListingHandler) writeListingsPage(w http.ResponseWriter, r *http.Request, filters listingsFilters) {
	ctx := r.Context()

	limit, err := parseListingLimit(r.URL.Query().Get("limit"))
	if err != nil {
		lh.logger.Error("parseListingLimit: failed", "err", err)
		httpx.ValidationError(w, err.Error(), http.StatusBadRequest, httpx.CodeValidationFailed, "limit")
		return
	}

	after := r.URL.Query().Get("after")
	rows, err := lh.queryListings(ctx, filters, after, limit+1)
	if errors.Is(err, errInvalidCursor) {
		httpx.ValidationError(w, "invalid cursor", http.StatusBadRequest, httpx.CodeValidationFailed, "after")
		return
	}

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

	out := ListListingsResponse{Data: listings}
	if len(listings) > limit {
		out.Data = listings[:limit]
		lastRow := out.Data[len(out.Data)-1]
		id, err := uuid.Parse(lastRow.ID)
		if err != nil {
			lh.logger.Error("bad listings id from db", "listing_id", lastRow.ID, "err", err)
			httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
			return
		}

		cursor, err := encodeCursor(listingCursor{
			ID:        id,
			CreatedAt: lastRow.CreatedAt,
			Version:   cursorVersion,
		})

		if err != nil {
			lh.logger.Error("encode cursor failed", "err", err)
			httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
			return
		}

		out = ListListingsResponse{
			Data:       out.Data,
			NextCursor: &cursor,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(out)

}

func (lh ListingHandler) queryListings(ctx context.Context, filters listingsFilters, after string, limit int) (*sql.Rows, error) {

	var cur *listingCursor

	if after != "" {
		cursor, err := decodeCursor(after)
		if err != nil {
			return nil, err
		}
		cur = &cursor
	}
	query, args := buildListingsQuery(filters, cur, limit)
	return lh.db.QueryContext(ctx, query, args...)
}

func (lh ListingHandler) Update(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	requestId := middleware.RequestIDFromContext(ctx)
	id := r.PathValue("id")

	listingId, err := uuid.Parse(id)
	if err != nil {
		lh.logger.Error("invalid listing id", "err", err, "request_id", requestId)
		httpx.Error(w, "invalid listing id", http.StatusBadRequest, httpx.CodeValidationFailed)
		return
	}

	userID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		lh.logger.Error("no userid found in context", "request_id", requestId)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	var req UpdateListingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		lh.logger.Error("listing update decode error", "err", err, "request_id", requestId, "user_id", userID)
		httpx.Error(w, "invalid body", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	if err := req.Validate(); err != nil {
		var verr *ValidationError
		errors.As(err, &verr)
		httpx.ValidationError(w, err.Error(), http.StatusUnprocessableEntity, httpx.CodeValidationFailed, verr.Field)
		return
	}

	row := lh.db.QueryRowContext(ctx,
		`UPDATE listings SET title=$1,description=$2,price=$3,city=$4
		WHERE id = $5 AND user_id = $6 
		RETURNING id,title,description,price,city,status,created_at,user_id`,
		req.Title, req.Description, req.Price, req.City, listingId, userID)

	var out UpdateListingResponse
	err = row.Scan(&out.ID, &out.Title, &out.Description,
		&out.Price, &out.City, &out.Status, &out.CreatedAt, &out.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, "listing not found", http.StatusNotFound, httpx.CodeNotFound)
		return
	}
	if err != nil {
		lh.logger.Error("failed to scan updated listing", "err", err, "request_id", requestId, "listing_id", listingId, "user_id", userID)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	lh.logger.Info("listing updated successfully", "listing_id", listingId, "user_id", userID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(out)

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
		httpx.ValidationError(w, err.Error(), http.StatusUnprocessableEntity, httpx.CodeValidationFailed, verr.Field)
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

	row := tx.QueryRowContext(ctx, `INSERT INTO listings (id, user_id, title, description, price, city,category_id) 
	VALUES ($1, $2, $3, $4, $5, $6, $7) 
	RETURNING id,title,status,created_at`,
		listingID, userID, req.Title, req.Description, req.Price, req.City, req.CategoryID)

	var out CreateListingResponse
	if err := row.Scan(&out.ID, &out.Title, &out.Status, &out.CreatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			httpx.ValidationError(w, "category does not exist", http.StatusUnprocessableEntity, httpx.CodeValidationFailed, "category_id")
			return
		}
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
			&l.Price, &l.City, &l.Status, &l.CreatedAt, &l.UserID,
			&l.Category.ID, &l.Category.Name, &l.Category.Slug,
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

func parseListingLimit(raw string) (int, error) {
	if raw == "" {
		return defaultListingLimit, nil
	}

	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("limit must be the valid intiger")
	}

	if n < 1 || n > MaxListingLimit {
		return 0, fmt.Errorf("limit must be between 1 and 100")
	}
	return n, nil
}

func (lh ListingHandler) GetListingById(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	log := lh.logger.With("request_id", requestId)
	raw_id := r.PathValue("id")
	listing_id, err := uuid.Parse(raw_id)
	if err != nil {
		log.Error("Invalid listing id", "err", err, "listing_id", raw_id)
		httpx.Error(w, "invalid listing id", http.StatusBadRequest, httpx.CodeInvalidID)
		return
	}

	rows, err := lh.db.QueryContext(ctx,
		`SELECT l.id,l.title, l.description,
					l.price,l.city,l.status,l.created_at, 
					l.user_id, c.id as category_id,c.name, c.slug , i.id as image_id, i.object_key, i.position  
					FROM listings l
					JOIN categories c
					ON l.category_id = c.id
					LEFT JOIN images i 
					ON i.listing_id = l.id  
					WHERE l.id = $1
					AND l.status=$2
					ORDER BY i.position`, listing_id, "ready")

	if err != nil {
		log.Error("db.QueryContext:single sisting", "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	defer rows.Close()

	listingSlice, err := lh.collapse(rows)
	if err != nil {
		log.Error("collapse listings failed", "err", err)
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	if len(listingSlice) == 0 {
		httpx.Error(w, "listing not found", http.StatusNotFound, httpx.CodeNotFound)
		return
	}

	listing := listingSlice[0]

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(listing)

}

func (lh ListingHandler) ContactSeller(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	log := lh.logger.With("request_id", requestId)
	rawId := r.PathValue("id")
	listingID, err := uuid.Parse(rawId)
	if err != nil {
		log.Error("Invalid listing id", "err", err, "listing_id", rawId)
		httpx.Error(w, "invalid listing id", http.StatusBadRequest, httpx.CodeInvalidID)
		return
	}

	rows := lh.db.QueryRowContext(ctx,
		`SELECT l.id, u.name, u.phone FROM users u JOIN listings l ON u.id = l.user_id WHERE l.id = $1 AND status = 'ready'`, listingID)
	var c ContactSellerResponse
	var phone sql.NullString
	if err := rows.Scan(&c.ID, &c.Name, &phone); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Error(w, "listing not found", http.StatusNotFound, httpx.CodeNotFound)
			return
		}
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}
	if !phone.Valid {
		httpx.Error(w, "seller has not shared the contact number", http.StatusNotFound, httpx.CodeNotFound)
		return
	}
	c.Phone = phone.String

	log.Info("seller contact viewed", "listing_id", listingID)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store") // browser/proxy phone number save na kare
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(c)
}
