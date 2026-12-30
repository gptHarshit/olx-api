package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/middleware"
)

func (lh ListingHandler) MyListing(w http.ResponseWriter, r *http.Request) {

	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)

	userID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		lh.logger.Error("user Id: My Listings", "requestID", requestId, "userID", userID)
		httpx.Error(w, "not a valid user", http.StatusBadRequest, httpx.CodeInvalidID)
		return
	}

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

	filters.UserID = &userID

	limit, err := parseListingLimit(r.URL.Query().Get("limit"))
	if err != nil {
		lh.logger.Error("parseListingLimit: failed", "err", err)
		httpx.ValidationError(w, err.Error(), http.StatusBadRequest, httpx.CodeValidationFailed, "limit")
		return
	}

	rawStatus := strings.TrimSpace(r.URL.Query().Get("status"))
	filters.Status = "" // default: sab status
	if rawStatus != "" {
		status, ok := canonicalListingStatus(rawStatus)
		if !ok {
			httpx.ValidationError(w, "status: must be one of ready, processing, rejected",
				http.StatusBadRequest, httpx.CodeValidationFailed, "status")
			return
		}
		filters.Status = status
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

func (lh ListingHandler) GetMyListingById(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	log := lh.logger.With("request_id", requestId)

	UserID, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		log.Error("Invalid user id", "requestId", requestId)
		httpx.Error(w, "invalid user id", http.StatusBadRequest, httpx.CodeInvalidID)
		return
	}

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
					AND l.user_id = $2
					ORDER BY i.position`, listing_id, UserID)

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
