package handlers

const (
	maxImagePerListingAllowed  = 10
	minImagePerListingAllowed  = 1
	maxImageSizeAllowed = 5 * 1024 * 1024
)

var allowedImageType = map[string]string{
	"image/jpeg": "jpg",
	"image.png":  "png",
	"image/webp": "webp",
}
