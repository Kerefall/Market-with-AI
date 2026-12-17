DROP FUNCTION effective_product_variants(BIGINT, JSONB, TIMESTAMPTZ);
DROP FUNCTION effective_product_price(BIGINT, NUMERIC, TIMESTAMPTZ);
DROP TABLE product_discount_items, product_discounts, shop_collection_items, shop_collections;
ALTER TABLE shops DROP COLUMN hero_image_url, DROP COLUMN footer_image_url;
