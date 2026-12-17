ALTER TABLE shops ADD COLUMN hero_image_url TEXT NOT NULL DEFAULT '';
ALTER TABLE shops ADD COLUMN footer_image_url TEXT NOT NULL DEFAULT '';

CREATE TABLE shop_collections (
 id BIGSERIAL PRIMARY KEY,
 shop_id BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
 name TEXT NOT NULL,
 description TEXT NOT NULL DEFAULT '',
 cover_image_url TEXT NOT NULL DEFAULT '',
 active BOOLEAN NOT NULL DEFAULT TRUE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE shop_collection_items (
 collection_id BIGINT NOT NULL REFERENCES shop_collections(id) ON DELETE CASCADE,
 product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
 sort_order INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(collection_id, product_id)
);
CREATE INDEX shop_collections_owner ON shop_collections(shop_id, id);
CREATE TABLE product_discounts (
 id BIGSERIAL PRIMARY KEY,
 shop_id BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
 name TEXT NOT NULL,
 discount_percent INTEGER NOT NULL CHECK (discount_percent BETWEEN 1 AND 100),
 starts_at TIMESTAMPTZ NOT NULL,
 ends_at TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
 active BOOLEAN NOT NULL DEFAULT TRUE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE product_discount_items (
 discount_id BIGINT NOT NULL REFERENCES product_discounts(id) ON DELETE CASCADE,
 product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
 PRIMARY KEY(discount_id, product_id)
);
CREATE INDEX product_discounts_owner ON product_discounts(shop_id, id);
CREATE INDEX product_discount_lookup ON product_discount_items(product_id, discount_id);

-- Из пересекающихся скидок применяется наибольшая, исходная цена товара не меняется.
CREATE FUNCTION effective_product_price(pid BIGINT, base NUMERIC, at_time TIMESTAMPTZ)
RETURNS NUMERIC LANGUAGE SQL STABLE AS $$
 SELECT round(base * (100 - COALESCE(MAX(d.discount_percent), 0)) / 100, 2)
 FROM product_discount_items i JOIN product_discounts d ON d.id=i.discount_id
 JOIN products p ON p.id=i.product_id AND p.shop_id=d.shop_id
 WHERE i.product_id=pid AND d.active AND d.starts_at<=at_time AND d.ends_at>at_time
$$;
CREATE FUNCTION effective_product_variants(pid BIGINT, variants JSONB, at_time TIMESTAMPTZ)
RETURNS JSONB LANGUAGE SQL STABLE AS $$
 SELECT COALESCE(jsonb_agg(v || jsonb_build_object('price', effective_product_price(pid,(v->>'price')::numeric,at_time))), '[]'::jsonb)
 FROM jsonb_array_elements(variants) v
$$;
