package handlers

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

const (
	statusReady           = "ready"
	statusProcessing      = "processing"
	statusRejected        = "rejected"
	defaultListingsStatus = "ready"
	MaxcityLength         = 100
)

type listingsFilters struct {
	Status   string
	City     string
	MinPrice *int64
	MaxPrice *int64
	Category string
	UserID   *uuid.UUID
}

func parseListingsFilters(params url.Values) (listingsFilters, error) {
	var f listingsFilters
	f.Status = defaultListingsStatus

	rawCity := strings.TrimSpace(params.Get("city"))
	if len(rawCity) > MaxcityLength {
		return listingsFilters{}, &ValidationError{
			Field: "city",
			Msg:   fmt.Sprintf("must be less than %d characters", MaxcityLength),
		}
	}
	f.City = rawCity

	rawCategory := strings.TrimSpace(params.Get("category"))
	err := validateSlug(rawCategory, "category")
	if err != nil {
		return listingsFilters{}, &ValidationError{
			Field: "category",
			Msg:   "must be a valid slug",
		}
	}

	if len(rawCategory) > MaxcityLength {
		return listingsFilters{}, &ValidationError{
			Field: "category",
			Msg:   fmt.Sprintf("must be less than %d characters", MaxcityLength),
		}
	}
	f.Category = rawCategory

	minPrice, err := parsePrice(params.Get("min_price"), "min_price")
	if err != nil {
		return listingsFilters{}, err
	}

	maxPrice, err := parsePrice(params.Get("max_price"), "max_price")
	if err != nil {
		return listingsFilters{}, err
	}

	f.MinPrice = minPrice
	f.MaxPrice = maxPrice
	return f, nil
}

func parsePrice(rawPrice, field string) (*int64, error) {
	if rawPrice == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(rawPrice, 10, 64)
	if err != nil {
		return nil, &ValidationError{
			Field: field,
			Msg:   "must be a valid integer",
		}
	}
	if n < 0 {
		return nil, &ValidationError{
			Field: field,
			Msg:   "must be a non-negative integer",
		}
	}
	return &n, nil
}

func canonicalListingStatus(rawStatus string) (string, bool) {
	switch rawStatus {
	case statusReady:
		return statusReady, true
	case statusProcessing:
		return statusProcessing, true
	case statusRejected:
		return statusRejected, true
	default:
		return "", false
	}
}

// l2.status = 'ready'
// AND l2.city = $1
// AND l2.price >= $2
// AND l2.price <= $3
// AND (l2.created_at,l2.id) < ($1, $2)

const queryTemplate = `SELECT l.id, l.title, l.description, l.price, 
	    l.city,  l.status, l.created_at, l.user_id,c.id,c.name,c.slug,  i.id AS image_id, i.object_key, i.position
		FROM listings l
		JOIN categories c ON l.category_id = c.id
		LEFT JOIN images i ON i.listing_id = l.id
		WHERE l.id IN 
		(
		SELECT id FROM listings l2 
		WHERE 
		%s
		ORDER BY l2.created_at DESC, l2.id DESC LIMIT $%d
		)
		ORDER BY l.created_at DESC, l.id DESC, i.position`

func buildListingsQuery(filter listingsFilters, cur *listingCursor, limit int) (string, []any) {
	where := []string{}
	args := []any{}

	if filter.Status != "" {
		where = append(where, fmt.Sprintf("l2.status = '%s'", filter.Status))
	}

	if filter.City != "" {
		args = append(args, strings.ToLower(filter.City))
		where = append(where, fmt.Sprintf("Lower(l2.city) = $%d", len(args))) //"city = $%1"
	}

	if filter.Category != "" {
		args = append(args, filter.Category)
		where = append(where, fmt.Sprintf(
			"l2.category_id = (SELECT id FROM categories WHERE slug = $%d)", len(args)))
	}

	// if string(*filter.UserID[:]) != nil {
	if filter.UserID != nil {
		args = append(args, *filter.UserID)
		where = append(where, fmt.Sprintf("l2.user_id = $%d", len(args)))
	}

	if filter.MinPrice != nil {
		args = append(args, *filter.MinPrice)
		where = append(where, fmt.Sprintf("l2.price >= $%d", len(args)))
	}

	if filter.MaxPrice != nil {
		args = append(args, *filter.MaxPrice)
		where = append(where, fmt.Sprintf("l2.price <= $%d", len(args)))
	}

	if cur != nil {
		args = append(args, cur.CreatedAt, cur.ID)
		where = append(where, fmt.Sprintf("(l2.created_at,l2.id) < ($%d, $%d)", len(args)-1, len(args)))
	}

	args = append(args, limit)
	query := fmt.Sprintf(queryTemplate, strings.Join(where, " AND "), len(args))
	return query, args
}
