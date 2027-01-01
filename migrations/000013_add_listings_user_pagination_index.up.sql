CREATE INDEX listings_user_pagination_index
ON listings (user_id, created_at DESC, id DESC);