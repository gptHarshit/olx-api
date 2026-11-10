package handlers

import (
	"fmt"

	"github.com/google/uuid"
)

const (
	maxImagePerListingAllowed = 10
	minImagePerListingAllowed = 1
	maxImageSizeAllowed       = 5 * 1024 * 1024
	uploadPrefix              = "uploads"
)

var allowedImageType = map[string]string{
	"image/jpeg": "jpg",
	"image.png":  "png",
	"image/webp": "webp",
}

func mintUploadKey(userID uuid.UUID, ext string) string {
	return fmt.Sprintf("%s/%s/%s.%s", uploadPrefix, userID, uuid.New(), ext)
}
