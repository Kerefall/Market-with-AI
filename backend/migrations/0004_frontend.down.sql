DROP TABLE stock_movements;
ALTER TABLE product_attributes DROP COLUMN group_name;
DROP INDEX idx_products_sku;
UPDATE products SET status = 'pending' WHERE status = 'draft';
ALTER TABLE products DROP CONSTRAINT products_status_check;
ALTER TABLE products ADD CONSTRAINT products_status_check CHECK (status IN ('pending','published','rejected'));
ALTER TABLE products DROP COLUMN sku, DROP COLUMN brand, DROP COLUMN details, DROP COLUMN tags, DROP COLUMN variants;
ALTER TABLE shops DROP COLUMN phone, DROP COLUMN email, DROP COLUMN legal_form, DROP COLUMN legal_name, DROP COLUMN tax_id, DROP COLUMN address, DROP COLUMN bank_account;
