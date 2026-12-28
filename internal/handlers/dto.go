package handlers

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ContactSellerResponse struct {
	ID    string `json:"listing_id"`
	Phone string `json:"phone"`
	Name  string `json:"seller_name"`
}

type CreateListingRequest struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Price       int64    `json:"price"`
	City        string   `json:"city"`
	CategoryID  string   `json:"category_id"`
	ImageKeys   []string `json:"image_keys"`
}

type ImageResponse struct {
	ID        string `json:"id"`
	ObjectKey string `json:"object_key"`
	Position  int16  `json:"position"`
}

type ListListingsResponse struct {
	Data       []GetListingResponse `json:"data"`
	NextCursor *string              `json:"next_cursor"`
}
type Category struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

type GetListingResponse struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Price       int64           `json:"price"`
	City        string          `json:"city"`
	Status      string          `json:"status"`
	UserID      uuid.UUID       `json:"user_id"`
	Category    Category        `json:"category"`
	Images      []ImageResponse `json:"images"`
	CreatedAt   time.Time       `json:"created_at"`
}

type CreateListingResponse struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type UpdateListingRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Price       int64  `json:"price"`
	City        string `json:"city"`
}

type UpdateListingResponse struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Price       int64     `json:"price"`
	City        string    `json:"city"`
	UserID      uuid.UUID `json:"user_id"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

type ValidationError struct {
	Field string
	Msg   string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Msg)
}

func (req UpdateListingRequest) Validate() error {
	return validateListingFields(req.Title, req.Description, req.City, req.Price)
}

func (req CreateListingRequest) Validate() error {

	if err := validateListingFields(req.Title, req.Description, req.City, req.Price); err != nil {
		return err
	}

	if req.CategoryID == "" {
		return &ValidationError{Field: "category_id", Msg: "must not be empty"}
	}

	if _, err := uuid.Parse(req.CategoryID); err != nil {
		return &ValidationError{Field: "category_id", Msg: "not a valid Id"}
	}

	return nil
}

func validateListingFields(title, description, city string, price int64) error {
	if strings.TrimSpace(title) == "" {
		return &ValidationError{Field: "title", Msg: "must not be empty"}
	}
	if len(title) > 200 {
		return &ValidationError{Field: "title", Msg: "must be at most 200 characters"}
	}
	if strings.TrimSpace(description) == "" {
		return &ValidationError{Field: "description", Msg: "must not be empty"}
	}
	if len(description) > 5000 {
		return &ValidationError{Field: "description", Msg: "must be at most 5000 characters"}
	}
	if price <= 0 {
		return &ValidationError{Field: "price", Msg: "must be greater than 0"}
	}
	if strings.TrimSpace(city) == "" {
		return &ValidationError{Field: "city", Msg: "must not be empty"}
	}
	return nil
}
