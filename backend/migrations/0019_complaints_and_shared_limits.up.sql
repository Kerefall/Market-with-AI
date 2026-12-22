-- Счётчики попыток входа, общие для всех экземпляров API. Ключ — хеш: адреса и email здесь не хранятся.
CREATE TABLE rate_limits (
    key TEXT PRIMARY KEY,
    tokens DOUBLE PRECISION NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Жалобы посетителей на товар, магазин или отзыв.
CREATE TABLE complaints (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id BIGINT REFERENCES products(id) ON DELETE CASCADE,
    shop_id BIGINT REFERENCES shops(id) ON DELETE CASCADE,
    review_id BIGINT REFERENCES reviews(id) ON DELETE CASCADE,
    user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    reason TEXT NOT NULL CHECK (reason IN ('fake', 'prohibited', 'fraud', 'offensive', 'other')),
    comment TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'dismissed')),
    resolution TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(product_id, shop_id, review_id) = 1)
);
CREATE INDEX idx_complaints_queue ON complaints((status = 'pending') DESC, id DESC);
-- Один человек — одна открытая жалоба на один объект.
CREATE UNIQUE INDEX idx_complaints_once ON complaints(user_id, COALESCE(product_id, 0), COALESCE(shop_id, 0), COALESCE(review_id, 0))
    WHERE status = 'pending' AND user_id IS NOT NULL;
