package handlers

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gptHarshit/olx-api/internal/httpx"
	"github.com/gptHarshit/olx-api/internal/middleware"
	"github.com/gptHarshit/olx-api/internal/storage"
)

type UploadHandler struct {
	logger *slog.Logger
	store  *storage.Client
}

func NewUploadHandler(logger *slog.Logger, store *storage.Client) *UploadHandler {
	return &UploadHandler{
		logger: logger,
		store:  store,
	}
}

func (uh UploadHandler) Presign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestId := middleware.RequestIDFromContext(ctx)
	log := uh.logger.With("request_id", requestId)
	UserID, ok := middleware.UserIDFromContext(ctx)
	fmt.Println("User ID", UserID)
	if !ok {
		log.Error("no userid found in context")
		httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
		return
	}

	var req PresignRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		log.Error("json in not valid", "user_id", UserID)
		httpx.Error(w, "invlaid request", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	fmt.Println(req)

	if len(req.Files) < minImagePerListingAllowed {
		log.Error("Does not send any image with the request body", "user_id", UserID)
		httpx.Error(w, "file must not be empty", http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	if len(req.Files) > maxImagePerListingAllowed {
		log.Error("Does not send any image with the request body", "user_id", UserID)
		httpx.Error(w, fmt.Sprintf("a listing can have atmost %d images", maxImagePerListingAllowed), http.StatusBadRequest, httpx.CodeMalformedJSON)
		return
	}

	uploads := make([]PresignUpload, 0, len(req.Files))

	for _, f := range req.Files {

		extension, ok := allowedImageType[f.ContentType]
		if !ok {
			log.Error("Uploaded file type other then allowed", "user_id", UserID)
			httpx.Error(w, "file type must be image/jpeg,image/webp,image/png", http.StatusBadRequest, httpx.CodeMalformedJSON)
			return
		}

		if f.SizeBytes <= 0 || f.SizeBytes > maxImageSizeAllowed {
			log.Error("Uploaded image greater then the allowed size", "user_id", UserID)
			httpx.Error(w, fmt.Sprintf("image size should be between 1 and  %d", maxImageSizeAllowed), http.StatusBadRequest, httpx.CodeMalformedJSON)
			return
		}
		fmt.Printf("Extension: %s", extension)
		key := mintUploadKey(UserID, extension)
		url, err := uh.store.PresignUpload(ctx, key, f.ContentType, f.SizeBytes, presignTTL)
		if err != nil {
			log.Error("presigned failed", "err", err, "key", key)
			httpx.Error(w, "something went wrong", http.StatusInternalServerError, httpx.CodeInternalError)
			return
		}

		uploads = append(uploads, PresignUpload{
			UploadURL: url,
			ObjectKey: key,
			ExpiresAt: time.Now().Add(presignTTL),
		})
	}

	log.Info("presined upload issued", "count", len(uploads))
	w.Header().Set("Content-Type", "application/json")

	out := PresignResponse{
		Uploads: uploads,
	}

	_ = json.NewEncoder(w).Encode(out)
}
