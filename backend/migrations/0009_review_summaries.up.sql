-- Кеш ИИ-выжимки отзывов: пересчитывается, когда меняется набор опубликованных отзывов (source_hash).
CREATE TABLE review_summaries (
    product_id   BIGINT PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
    summary      TEXT NOT NULL,
    source_hash  TEXT NOT NULL,
    provider     TEXT NOT NULL,
    review_count INTEGER NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
