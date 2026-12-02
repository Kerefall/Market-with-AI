CREATE TABLE IF NOT EXISTS checkout_requests (
    id UUID PRIMARY KEY,
    fingerprint TEXT NOT NULL,
    order_ids BIGINT[] NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
