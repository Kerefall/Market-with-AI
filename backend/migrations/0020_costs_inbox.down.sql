DROP TABLE IF EXISTS notifications;
DROP INDEX IF EXISTS idx_items_product;
ALTER TABLE order_items DROP COLUMN IF EXISTS unit_cost;
ALTER TABLE products DROP COLUMN IF EXISTS cost;
