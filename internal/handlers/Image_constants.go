package handlers

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	maxImagePerListingAllowed = 10
	minImagePerListingAllowed = 1
	maxImageSizeAllowed       = 5 * 1024 * 1024
	uploadPrefix              = "uploads"
	listingPrefix             = "listings"
	presignTTL                = 5 * time.Minute
	imageExt                  = "jpg"
)

var allowedImageType = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
}

func mintImageKey(imageId uuid.UUID) string {
	return fmt.Sprintf("%s.%s", imageId, imageExt)
}

func mintUploadKey(userID uuid.UUID, ext string) string {
	return fmt.Sprintf("%s/%s/%s.%s", uploadPrefix, userID, uuid.New(), ext)
}

// {listingsPrefix}/{listingId}/{imageID}.jpg
func mintFinalObjectKey(listingId, imageID uuid.UUID) string {
	return fmt.Sprintf("%s/%s/%s.%s", listingPrefix, listingId, mintImageKey(imageID))
}

func ParseUploadKeys(key string, userID uuid.UUID) (uuid.UUID, string, error) {
	rest, ok := strings.CutPrefix(key, fmt.Sprintf("%s/%s/", uploadPrefix, userID))
	if !ok {
		return uuid.Nil, "", errors.New("object keys does not belongs to this user")
	}

	if strings.Contains(rest, "/") {
		return uuid.Nil, "", errors.New("object keys has unexpected shape")
	}

	base, ext, ok := strings.Cut(rest, ".")
	if !ok || !allowedExt(ext) {
		return uuid.Nil, "", errors.New("object keys invalid extension")
	}

	id, err := uuid.Parse(base)
	if err != nil {
		return uuid.Nil, "", errors.New("object keys is jot a well-formed upload key")
	}

	return id, ext, nil
}

func allowedExt(ext string) bool {
	for _, e := range allowedImageType {
		if e == ext {
			return true
		}
	}
	return false
}
