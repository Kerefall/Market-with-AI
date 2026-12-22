-- Модерация по версии содержимого: решение относится ровно к тому, что видел администратор.
ALTER TABLE products ADD COLUMN content_version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE shops ADD COLUMN content_version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE reviews ADD COLUMN content_version INTEGER NOT NULL DEFAULT 1;

-- Правки одобренного магазина ждут проверки здесь, а покупатели видят прежнюю версию.
ALTER TABLE shops ADD COLUMN pending_changes JSONB;
ALTER TABLE shops ADD COLUMN changes_reason TEXT NOT NULL DEFAULT '';

-- Подборки проверяются так же, как товары. Уже созданные остаются на витрине.
ALTER TABLE shop_collections ADD COLUMN status TEXT NOT NULL DEFAULT 'published' CHECK (status IN ('pending','published','rejected'));
ALTER TABLE shop_collections ALTER COLUMN status SET DEFAULT 'pending';
ALTER TABLE shop_collections ADD COLUMN reason TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_collections ADD COLUMN content_version INTEGER NOT NULL DEFAULT 1;

-- Журнал решений: отзывы, подборки и доступ пользователей.
ALTER TABLE moderation_records ADD COLUMN review_id BIGINT REFERENCES reviews(id) ON DELETE CASCADE;
ALTER TABLE moderation_records ADD COLUMN collection_id BIGINT REFERENCES shop_collections(id) ON DELETE CASCADE;
ALTER TABLE moderation_records ADD COLUMN user_id BIGINT REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE moderation_records DROP CONSTRAINT IF EXISTS moderation_records_check;
ALTER TABLE moderation_records ADD CONSTRAINT moderation_records_check
    CHECK (num_nonnulls(shop_id, product_id, review_id, collection_id, user_id) > 0);
CREATE INDEX idx_moderation_shop ON moderation_records(shop_id, id) WHERE shop_id IS NOT NULL;
CREATE INDEX idx_moderation_product ON moderation_records(product_id, id) WHERE product_id IS NOT NULL;

-- Магазин заблокированного продавца не торгует, пока продавца не разблокируют.
CREATE FUNCTION seller_active(owner BIGINT) RETURNS BOOLEAN LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM users u JOIN roles r ON r.id = u.role_id
                   WHERE u.id = owner AND r.name = 'seller' AND NOT u.is_blocked)
$$;

-- Кто загрузил файл: по этому считается квота продавца.
ALTER TABLE uploads ADD COLUMN user_id BIGINT REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX idx_uploads_user ON uploads(user_id, created_at) WHERE user_id IS NOT NULL;
