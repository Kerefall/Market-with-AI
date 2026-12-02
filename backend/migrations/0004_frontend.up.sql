ALTER TABLE shops
 ADD COLUMN phone TEXT NOT NULL DEFAULT '',
 ADD COLUMN email TEXT NOT NULL DEFAULT '',
 ADD COLUMN legal_form TEXT NOT NULL DEFAULT '',
 ADD COLUMN legal_name TEXT NOT NULL DEFAULT '',
 ADD COLUMN tax_id TEXT NOT NULL DEFAULT '',
 ADD COLUMN address TEXT NOT NULL DEFAULT '',
 ADD COLUMN bank_account TEXT NOT NULL DEFAULT '';

ALTER TABLE products
 ADD COLUMN sku TEXT NOT NULL DEFAULT '',
 ADD COLUMN brand TEXT NOT NULL DEFAULT '',
 ADD COLUMN details TEXT NOT NULL DEFAULT '',
 ADD COLUMN tags TEXT NOT NULL DEFAULT '',
 ADD COLUMN variants TEXT NOT NULL DEFAULT '';
ALTER TABLE products DROP CONSTRAINT products_status_check;
ALTER TABLE products ADD CONSTRAINT products_status_check CHECK (status IN ('draft','pending','published','rejected'));
UPDATE products SET sku = 'MP-' || LPAD(id::text, 3, '0') WHERE sku = '';
CREATE UNIQUE INDEX idx_products_sku ON products(shop_id, LOWER(sku)) WHERE deleted_at IS NULL AND sku <> '';
ALTER TABLE product_attributes ADD COLUMN group_name TEXT NOT NULL DEFAULT 'Обязательные';

CREATE TABLE stock_movements (
 id BIGSERIAL PRIMARY KEY,
 shop_id BIGINT NOT NULL REFERENCES shops(id),
 product_id BIGINT NOT NULL REFERENCES products(id),
 delta INTEGER NOT NULL CHECK (delta <> 0),
 kind TEXT NOT NULL CHECK (kind IN ('receipt','writeoff','reserve','return','adjustment')),
 note TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_stock_movements_shop ON stock_movements(shop_id, id DESC);
