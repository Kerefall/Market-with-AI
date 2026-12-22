-- Себестоимость: видна только продавцу. NULL — не указана.
ALTER TABLE products ADD COLUMN cost NUMERIC(12,2) CHECK (cost >= 0);
-- Себестоимость на момент продажи: её изменение не пересчитывает прошлую прибыль.
ALTER TABLE order_items ADD COLUMN unit_cost NUMERIC(12,2);
CREATE INDEX idx_items_product ON order_items(product_id);

-- Уведомления в кабинете продавца.
CREATE TABLE notifications (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    shop_id BIGINT REFERENCES shops(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    link TEXT NOT NULL DEFAULT '',
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_notifications_user ON notifications(user_id, id DESC);

-- Новые заказы, которые продавец ещё не взял в работу, сразу попадают в уведомления.
INSERT INTO notifications (user_id, shop_id, kind, title, link, created_at)
SELECT s.owner_id, s.id, 'order', 'Новый заказ ' || o.number, '/seller/orders', o.created_at
FROM orders o JOIN shops s ON s.id = o.shop_id
WHERE o.status = 'new' AND o.created_at >= now() - interval '30 days' ORDER BY o.created_at;

-- Примерная себестоимость демо-товаров: 50–65 % цены.
UPDATE products p SET cost = round(p.price * (0.5 + (p.id % 4) * 0.05), -1)
FROM shops s JOIN users u ON u.id = s.owner_id
WHERE s.id = p.shop_id AND u.email IN ('garden@shop.test', 'home@shop.test', 'tech@shop.test', 'craft@shop.test')
    AND p.cost IS NULL AND p.price >= 20;
