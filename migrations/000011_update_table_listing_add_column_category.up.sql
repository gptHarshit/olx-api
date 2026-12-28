ALTER TABLE listings ADD COLUMN category_id UUID REFERENCES categories(id);

UPDATE listings SET category_id = (SELECT id FROM categories WHERE slug = 'others');

ALTER TABLE listings ALTER COLUMN category_id SET NOT NULL;