BEGIN;

INSERT INTO roles (name) VALUES ('buyer') ON CONFLICT (name) DO NOTHING;
ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN phone TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN is_blocked BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE orders ADD COLUMN buyer_id BIGINT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE orders ADD COLUMN discount_amount NUMERIC(12,2) NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN promo_code TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_orders_buyer ON orders(buyer_id, created_at DESC);
ALTER TABLE products ADD COLUMN variant_rows JSONB NOT NULL DEFAULT '[]';
ALTER TABLE order_items ADD COLUMN variant_id TEXT NOT NULL DEFAULT '';
ALTER TABLE order_items ADD COLUMN variant_label TEXT NOT NULL DEFAULT '';
ALTER TABLE shops DROP CONSTRAINT shops_owner_id_key;
CREATE INDEX idx_shops_owner ON shops(owner_id);
ALTER TABLE shops DROP CONSTRAINT shops_status_check;
ALTER TABLE shops ADD CONSTRAINT shops_status_check CHECK (status IN ('pending','approved','rejected','blocked'));

CREATE TABLE buyer_addresses (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 method TEXT NOT NULL CHECK (method IN ('courier','pickup','collection')),
 address TEXT NOT NULL CHECK (length(address) BETWEEN 1 AND 500),
 is_default BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX idx_addresses_user ON buyer_addresses(user_id);
CREATE UNIQUE INDEX idx_addresses_default ON buyer_addresses(user_id, method) WHERE is_default;
CREATE TABLE favorites (
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
 PRIMARY KEY(user_id,product_id)
);

CREATE TABLE reviews (
 id BIGSERIAL PRIMARY KEY,
 product_id BIGINT NOT NULL REFERENCES products(id),
 user_id BIGINT NOT NULL REFERENCES users(id),
 rating INTEGER NOT NULL CHECK (rating BETWEEN 1 AND 5),
 body TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
 status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','published','rejected')),
 reason TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(product_id,user_id)
);
CREATE INDEX idx_reviews_product ON reviews(product_id,status);

CREATE TABLE promotions (
 id BIGSERIAL PRIMARY KEY,
 shop_id BIGINT NOT NULL REFERENCES shops(id),
 name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
 code TEXT NOT NULL CHECK (length(code) BETWEEN 1 AND 32),
 discount_percent INTEGER NOT NULL CHECK (discount_percent BETWEEN 1 AND 100),
 min_amount NUMERIC(12,2) NOT NULL DEFAULT 0 CHECK (min_amount>=0),
 starts_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 ends_at TIMESTAMPTZ NOT NULL,
 usage_limit INTEGER NOT NULL DEFAULT 100 CHECK (usage_limit>0),
 used_count INTEGER NOT NULL DEFAULT 0,
 active BOOLEAN NOT NULL DEFAULT TRUE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(shop_id,code),
 CHECK(ends_at>starts_at)
);

CREATE TABLE assistant_settings (
 id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
 system_prompt TEXT NOT NULL,
 daily_limit INTEGER NOT NULL CHECK(daily_limit BETWEEN 1 AND 10000)
);
INSERT INTO assistant_settings(id,system_prompt,daily_limit) VALUES
 (TRUE,'Ты Люся, помощник продавца на Market. Помогай составлять описания товаров, проверять остатки и разбираться в продажах. Если данных для ответа не хватает, скажи об этом.',55);
CREATE TABLE assistant_conversations (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 shop_id BIGINT NOT NULL REFERENCES shops(id),
 title TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE assistant_messages (
 id BIGSERIAL PRIMARY KEY,
 conversation_id BIGINT NOT NULL REFERENCES assistant_conversations(id) ON DELETE CASCADE,
 role TEXT NOT NULL CHECK(role IN ('user','assistant')),
 content TEXT NOT NULL CHECK(length(content) BETWEEN 1 AND 12000),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE ai_requests DROP CONSTRAINT ai_requests_type_check;
ALTER TABLE ai_requests ADD CONSTRAINT ai_requests_type_check CHECK(type IN ('description','price','chat','photo'));

COMMIT;
