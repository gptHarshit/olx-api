package jobs

import (
	"github.com/google/uuid"
)

type ImageSource struct {
	UploadKey string `json:"upload_key"`
	ObjectKey string `json:"object_key"`
}

type ProcessImagePayload struct {
	ListingID uuid.UUID     `json:"listing_id"`
	Sources   []ImageSource `json:"sources"`
}

const KindProcessListingImage = "process_listing_image"
