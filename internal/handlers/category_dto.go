package handlers

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type AddCategoryRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type AddCategoryResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
}

type GetCategoryResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
}

func (req AddCategoryRequest) Validate() error {
	// name khaali → ValidationError, Field: "name"
	if strings.TrimSpace(req.Name) == "" {
		return &ValidationError{
			Field: "name",
			Msg:   "name must not be empty",
		}
	}
	// slug khaali → ValidationError, Field: "slug"
	if strings.TrimSpace(req.Slug) == "" {
		return &ValidationError{
			Field: "slug",
			Msg:   "slug must not be empty",
		}
	}
	return nil
}
