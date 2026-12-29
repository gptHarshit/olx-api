CREATE INDEX listings_category_pagination_index ON listings
(category_id, created_at DESC, id DESC) WHERE status = 'ready';