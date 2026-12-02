-- Полнотекстовый поиск с русской морфологией: «секаторы» находит «секатор».
-- Вес: название (A) важнее бренда и тегов (B), они важнее описания (C).
ALTER TABLE products ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('russian', coalesce(name, '')), 'A') ||
    setweight(to_tsvector('russian', coalesce(brand, '') || ' ' || coalesce(tags, '')), 'B') ||
    setweight(to_tsvector('russian', coalesce(description, '')), 'C')
) STORED;
CREATE INDEX idx_products_search ON products USING GIN (search_vector);
