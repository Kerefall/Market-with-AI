-- Итоговые демо-данные: магазины, товары с фото, заказы, скидки, промокоды, подборки, отзывы и аккаунты всех ролей.
-- Логины: buyer@shop.test / buyer12345, tech@shop.test и craft@shop.test / seller12345 (остальные — в 0002_demo.sql).
-- Если демо-данных 0002 в базе нет, миграция ничего не делает. Записи, которые уже есть, не меняются.
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM users WHERE email = 'admin@shop.test') THEN
  RETURN;
 END IF;

 -- Аккаунты. У авторов отзывов случайный пароль: войти под ними нельзя.
 INSERT INTO users (email, password_hash, role_id, display_name, phone)
 SELECT v.email, crypt(COALESCE(v.pass, gen_random_uuid()::text), gen_salt('bf', 10)), r.id, v.name, v.phone
 FROM (VALUES
  ('buyer@shop.test', 'buyer12345',  'buyer',  'Анна Смирнова',   '+79001112233'),
  ('tech@shop.test',  'seller12345', 'seller', 'Игорь Лебедев',   '+79008889900'),
  ('craft@shop.test', 'seller12345', 'seller', 'Вера Соколова',   '+79007776655'),
  ('olga.demo@shop.test',  NULL,     'buyer',  'Ольга Кузнецова', '+79003334455'),
  ('ivan.demo@shop.test',  NULL,     'buyer',  'Иван Петров',     '+79002223344'),
  ('maria.demo@shop.test', NULL,     'buyer',  'Мария Орлова',    '+79005556677')
 ) AS v(email, pass, role, name, phone) JOIN roles r ON r.name = v.role
 ON CONFLICT (email) DO NOTHING;

 -- Магазины: один работает, второй ждёт проверки администратором.
 INSERT INTO shops (owner_id, name, description, contacts, phone, email, address, status)
 SELECT u.id, v.name, v.descr, v.phone || ', ' || v.email, v.phone, v.email, v.address, v.status
 FROM (VALUES
  ('tech@shop.test',  'Техника рядом', 'Небольшая электроника для дома и работы: звук, свет, полезные мелочи.', '+7 900 888-99-00', 'Екатеринбург, ул. Малышева, 51', 'approved'),
  ('craft@shop.test', 'Мастерская подарков', 'Подарки ручной работы и упаковка к празднику.', '+7 900 777-66-55', 'Екатеринбург, ул. Вайнера, 9', 'pending')
 ) AS v(email, name, descr, phone, address, status) JOIN users u ON u.email = v.email
 WHERE NOT EXISTS (SELECT 1 FROM shops s WHERE s.owner_id = u.id)
 ORDER BY v.status;

 UPDATE shops s SET hero_image_url = '/images/storefront/home-editorial.webp', footer_image_url = '/images/storefront/studio.webp'
 FROM users u WHERE u.id = s.owner_id AND u.email = 'home@shop.test' AND s.name = 'Уютный дом' AND s.hero_image_url = '' AND s.footer_image_url = '';

 -- Товары
 INSERT INTO products (shop_id, category_id, name, description, price, stock, status, sku, brand, tags)
 SELECT s.id, c.id, v.name, v.descr, v.price, v.stock, v.status, v.sku, v.brand, v.tags
 FROM (VALUES
  ('garden@shop.test', 'Садовый уголок', 'Садовые инструменты', 'Грабли веерные', 'Лёгкие веерные грабли для уборки листвы и скошенной травы. Гибкие зубья не повреждают газон.', 740, 18, 'published', 'DEMO-101', '', 'грабли, уборка листьев'),
  ('home@shop.test', 'Уютный дом', 'Декор для дома', 'Подушка декоративная', 'Мягкая подушка для дивана или кресла. Чехол снимается, поэтому за ней легко ухаживать.', 890, 22, 'published', 'DEMO-201', '', 'подушка, декор гостиной'),
  ('home@shop.test', 'Уютный дом', 'Подарки', 'Кружка керамическая', 'Кружка для чая и кофе с контрастной полосой. Подходит для дома и офиса.', 420, 35, 'published', 'DEMO-202', '', 'кружка, подарок'),
  ('tech@shop.test', 'Техника рядом', 'Электроника', 'Наушники беспроводные', 'Полноразмерные наушники с мягкими амбушюрами для музыки, звонков и дороги.', 3990, 12, 'published', 'DEMO-301', 'Sound One', 'наушники, bluetooth'),
  ('tech@shop.test', 'Техника рядом', 'Электроника', 'Лампа настольная', 'Настольная лампа с поворотным плафоном для работы и чтения.', 1890, 9, 'published', 'DEMO-302', '', 'лампа, свет для работы'),
  ('tech@shop.test', 'Техника рядом', 'Электроника', 'Колонка портативная', 'Компактная колонка для дома, дачи и поездок. Удобно носить за ручку.', 2790, 4, 'published', 'DEMO-303', 'Sound One', 'колонка, bluetooth'),
  ('craft@shop.test', 'Мастерская подарков', 'Подарки', 'Подарочная коробка с лентой', 'Плотная коробка с лентой для небольшого подарка.', 350, 40, 'pending', 'DEMO-401', '', 'упаковка, подарок')
 ) AS v(email, shop, cat, name, descr, price, stock, status, sku, brand, tags)
 JOIN users u ON u.email = v.email JOIN shops s ON s.owner_id = u.id AND s.name = v.shop
 LEFT JOIN categories c ON c.name = v.cat
 WHERE NOT EXISTS (SELECT 1 FROM products p WHERE p.shop_id = s.id AND (p.name = v.name OR lower(p.sku) = lower(v.sku)))
 -- Витрина без ?shop= открывает магазин самого нового товара: пусть это будет «Уютный дом» с оформленной главной.
 ORDER BY v.email = 'home@shop.test', v.sku;

 INSERT INTO product_attributes (product_id, name, value)
 SELECT p.id, v.name, v.value FROM (VALUES
  ('DEMO-101', 'Материал ручки', 'дерево'), ('DEMO-101', 'Назначение', 'листва и трава'),
  ('DEMO-201', 'Размер', '45×45 см'), ('DEMO-201', 'Чехол', 'съёмный'),
  ('DEMO-202', 'Объём', '350 мл'), ('DEMO-202', 'Материал', 'керамика'),
  ('DEMO-301', 'Подключение', 'Bluetooth'), ('DEMO-301', 'Время работы', '20 часов'),
  ('DEMO-302', 'Мощность', '8 Вт'), ('DEMO-302', 'Источник света', 'светодиоды'),
  ('DEMO-303', 'Подключение', 'Bluetooth'), ('DEMO-303', 'Время работы', '10 часов'),
  ('DEMO-401', 'Размер', '20×20×15 см')
 ) AS v(sku, name, value) JOIN products p ON p.sku = v.sku
 WHERE NOT EXISTS (SELECT 1 FROM product_attributes a WHERE a.product_id = p.id AND a.name = v.name);

 -- Фото: вместо заглушек placehold.co и для новых товаров. Загруженные продавцами изображения не трогаем.
 CREATE TEMP TABLE demo_photos ON COMMIT DROP AS SELECT * FROM (VALUES
  ('Секатор профессиональный', '/images/storefront/pruning-shears.jpg'), ('Лейка 5 литров', '/images/storefront/watering-can.jpg'),
  ('Набор семян томатов', '/images/storefront/tomato-seeds.jpg'), ('Ваза стеклянная', '/images/storefront/vase.webp'),
  ('Свеча ароматическая', '/images/storefront/candle.webp'), ('Перчатки садовые', '/images/demo/gloves.svg'),
  ('Горшок керамический', '/images/demo/pot.svg'), ('Подарочный набор садовода', '/images/demo/gift-set.svg'),
  ('Плед флисовый', '/images/demo/plaid.svg'), ('Грабли веерные', '/images/demo/rake.svg'),
  ('Подушка декоративная', '/images/demo/pillow.svg'), ('Кружка керамическая', '/images/demo/mug.svg'),
  ('Наушники беспроводные', '/images/demo/headphones.svg'), ('Лампа настольная', '/images/demo/lamp.svg'),
  ('Колонка портативная', '/images/demo/speaker.svg'), ('Подарочная коробка с лентой', '/images/demo/gift-set.svg')
 ) AS v(name, url);
 UPDATE product_images i SET url = d.url FROM products p JOIN demo_photos d ON d.name = p.name
 WHERE i.product_id = p.id AND i.url = 'https://placehold.co/600x600?text=Product+' || p.id;
 INSERT INTO product_images (product_id, url)
 SELECT p.id, d.url FROM products p JOIN demo_photos d ON d.name = p.name
 WHERE p.sku LIKE 'DEMO-%' AND NOT EXISTS (SELECT 1 FROM product_images i WHERE i.product_id = p.id);

 -- Заказы за последние две недели, во всех статусах. Часть принадлежит аккаунту покупателя buyer@shop.test.
 INSERT INTO orders (shop_id, buyer_id, number, customer_name, customer_phone, customer_email, delivery_address, delivery_method, status, payment_status, promo_code, created_at)
 SELECT s.id, b.id, v.num, b.display_name, b.phone, b.email, v.address, v.method, v.status, v.pay, v.promo, now() - make_interval(hours => v.hours)
 FROM (VALUES
  ('ORD-DEMO-0101', 'garden@shop.test', 'buyer@shop.test',      'Екатеринбург, ул. Ленина, 1',        'courier',    'delivered',  'paid',   '',          300),
  ('ORD-DEMO-0102', 'home@shop.test',   'buyer@shop.test',      'Екатеринбург, ул. Ленина, 1',        'courier',    'delivered',  'paid',   '',          220),
  ('ORD-DEMO-0103', 'tech@shop.test',   'buyer@shop.test',      'Екатеринбург, ул. Малышева, 51',     'collection', 'shipped',    'paid',   'TECH5',     52),
  ('ORD-DEMO-0104', 'garden@shop.test', 'buyer@shop.test',      'Екатеринбург, ул. Ленина, 1',        'pickup',     'new',        'paid',   'GARDEN10',  5),
  ('ORD-DEMO-0105', 'garden@shop.test', 'olga.demo@shop.test',  'Челябинск, пр. Победы, 10',          'pickup',     'delivered',  'paid',   '',          260),
  ('ORD-DEMO-0106', 'garden@shop.test', 'ivan.demo@shop.test',  'Екатеринбург, ул. Мира, 5',          'courier',    'delivered',  'paid',   '',          118),
  ('ORD-DEMO-0107', 'garden@shop.test', 'maria.demo@shop.test', 'Екатеринбург, ул. Репина, 7',        'courier',    'assembling', 'paid',   '',          28),
  ('ORD-DEMO-0108', 'home@shop.test',   'olga.demo@shop.test',  'Челябинск, пр. Победы, 10',          'pickup',     'delivered',  'paid',   '',          190),
  ('ORD-DEMO-0109', 'home@shop.test',   'ivan.demo@shop.test',  'Екатеринбург, ул. Мира, 5',          'courier',    'delivered',  'paid',   'HOME15',    96),
  ('ORD-DEMO-0110', 'home@shop.test',   'maria.demo@shop.test', 'Екатеринбург, ул. Репина, 7',        'courier',    'new',        'paid',   '',          9),
  ('ORD-DEMO-0111', 'tech@shop.test',   'olga.demo@shop.test',  'Челябинск, пр. Победы, 10',          'pickup',     'delivered',  'paid',   '',          210),
  ('ORD-DEMO-0112', 'tech@shop.test',   'ivan.demo@shop.test',  'Екатеринбург, ул. Мира, 5',          'courier',    'delivered',  'paid',   '',          140),
  ('ORD-DEMO-0113', 'tech@shop.test',   'maria.demo@shop.test', 'Екатеринбург, ул. Репина, 7',        'courier',    'new',        'paid',   '',          14),
  ('ORD-DEMO-0114', 'tech@shop.test',   'ivan.demo@shop.test',  'Екатеринбург, ул. Мира, 5',          'courier',    'cancelled',  'unpaid', '',          70),
  ('ORD-DEMO-0115', 'garden@shop.test', 'ivan.demo@shop.test',  'Екатеринбург, ул. Мира, 5',          'courier',    'delivered',  'paid',   '',          75)
 ) AS v(num, seller, buyer, address, method, status, pay, promo, hours)
 JOIN users b ON b.email = v.buyer
 JOIN LATERAL (SELECT s.id FROM shops s JOIN users u ON u.id = s.owner_id WHERE u.email = v.seller ORDER BY s.id LIMIT 1) s ON TRUE
 ON CONFLICT (number) DO NOTHING;

 CREATE TEMP TABLE demo_orders ON COMMIT DROP AS
 SELECT o.* FROM orders o WHERE o.number BETWEEN 'ORD-DEMO-0101' AND 'ORD-DEMO-0115' AND NOT EXISTS (SELECT 1 FROM order_items i WHERE i.order_id = o.id);

 INSERT INTO order_items (order_id, product_id, product_name, quantity, unit_price)
 SELECT o.id, p.id, p.name, v.qty, p.price FROM (VALUES
  ('ORD-DEMO-0101', 'Секатор профессиональный', 1), ('ORD-DEMO-0101', 'Перчатки садовые', 2),
  ('ORD-DEMO-0102', 'Плед флисовый', 1), ('ORD-DEMO-0102', 'Свеча ароматическая', 2),
  ('ORD-DEMO-0103', 'Наушники беспроводные', 1),
  ('ORD-DEMO-0104', 'Лейка 5 литров', 1), ('ORD-DEMO-0104', 'Набор семян томатов', 4),
  ('ORD-DEMO-0105', 'Секатор профессиональный', 1), ('ORD-DEMO-0106', 'Секатор профессиональный', 2),
  ('ORD-DEMO-0107', 'Грабли веерные', 1), ('ORD-DEMO-0107', 'Перчатки садовые', 1),
  ('ORD-DEMO-0108', 'Плед флисовый', 2), ('ORD-DEMO-0109', 'Плед флисовый', 1), ('ORD-DEMO-0109', 'Подушка декоративная', 2),
  ('ORD-DEMO-0110', 'Кружка керамическая', 3),
  ('ORD-DEMO-0111', 'Наушники беспроводные', 1), ('ORD-DEMO-0112', 'Лампа настольная', 1), ('ORD-DEMO-0112', 'Наушники беспроводные', 1),
  ('ORD-DEMO-0113', 'Колонка портативная', 1), ('ORD-DEMO-0114', 'Колонка портативная', 1),
  ('ORD-DEMO-0115', 'Лейка 5 литров', 2)
 ) AS v(num, product, qty)
 JOIN demo_orders o ON o.number = v.num
 JOIN LATERAL (SELECT * FROM products p WHERE p.name = v.product AND p.shop_id = o.shop_id ORDER BY p.id LIMIT 1) p ON TRUE;

 UPDATE orders o SET discount_amount = d.discount, total_amount = d.subtotal - d.discount
 FROM (SELECT i.order_id, sum(i.quantity * i.unit_price) AS subtotal,
        round(sum(i.quantity * i.unit_price) * CASE x.promo_code WHEN 'GARDEN10' THEN 10 WHEN 'HOME15' THEN 15 WHEN 'TECH5' THEN 5 ELSE 0 END / 100, 2) AS discount
       FROM order_items i JOIN demo_orders x ON x.id = i.order_id GROUP BY i.order_id, x.promo_code) d
 WHERE o.id = d.order_id;
 -- Заказ без товаров возможен, только если продавец успел их удалить: такие записи не нужны.
 DELETE FROM orders o USING demo_orders d WHERE o.id = d.id AND NOT EXISTS (SELECT 1 FROM order_items i WHERE i.order_id = o.id);

 INSERT INTO order_status_history (order_id, status, changed_by, changed_at)
 SELECT o.id, st.status, CASE WHEN st.pos > 0 THEN s.owner_id END, o.created_at + st.pos * interval '1 hour'
 FROM demo_orders o JOIN orders live ON live.id = o.id JOIN shops s ON s.id = o.shop_id
 CROSS JOIN (VALUES ('new', 0), ('assembling', 1), ('shipped', 2), ('delivered', 3), ('cancelled', 1)) AS st(status, pos)
 WHERE CASE o.status WHEN 'cancelled' THEN st.status IN ('new', 'cancelled')
       ELSE st.status <> 'cancelled' AND st.pos <= array_position(ARRAY['new','assembling','shipped','delivered'], o.status) - 1 END
 ORDER BY o.id, st.pos;

 INSERT INTO payments (order_id, amount, status, created_at)
 SELECT o.id, o.total_amount, 'success', o.created_at FROM orders o JOIN demo_orders d ON d.id = o.id WHERE o.payment_status = 'paid';

 -- Промокоды: действующие, завершённый и выключенный.
 INSERT INTO promotions (shop_id, name, code, discount_percent, min_amount, starts_at, ends_at, usage_limit, used_count, active)
 SELECT s.id, v.name, v.code, v.pct, v.min, now() - make_interval(days => v.from_days), now() + make_interval(days => v.to_days), v.lim, v.used, v.active
 FROM (VALUES
  ('garden@shop.test', 'Скидка на первый заказ', 'GARDEN10', 10, 500, 20, 180, 500, 1, TRUE),
  ('garden@shop.test', 'Осенняя распродажа', 'AUTUMN20', 20, 1000, 60, -10, 100, 14, TRUE),
  ('home@shop.test', 'Уют в подарок', 'HOME15', 15, 1500, 20, 180, 300, 1, TRUE),
  ('tech@shop.test', 'Скидка 5% на технику', 'TECH5', 5, 0, 20, 180, 1000, 1, TRUE),
  ('tech@shop.test', 'Закрытая акция', 'VIP30', 30, 5000, 20, 180, 10, 0, FALSE)
 ) AS v(seller, name, code, pct, min, from_days, to_days, lim, used, active)
 JOIN LATERAL (SELECT s.id FROM shops s JOIN users u ON u.id = s.owner_id WHERE u.email = v.seller ORDER BY s.id LIMIT 1) s ON TRUE
 ON CONFLICT (shop_id, code) DO NOTHING;

 -- Скидки на товары: в каталоге видны старая и новая цена.
 INSERT INTO product_discounts (shop_id, name, discount_percent, starts_at, ends_at)
 SELECT s.id, v.name, v.pct, now() - interval '1 day', now() + interval '180 days'
 FROM (VALUES ('garden@shop.test', 'Инструменты недели', 15), ('home@shop.test', 'Тёплая зима', 20), ('tech@shop.test', 'Рабочее место', 10)) AS v(seller, name, pct)
 JOIN LATERAL (SELECT s.id FROM shops s JOIN users u ON u.id = s.owner_id WHERE u.email = v.seller ORDER BY s.id LIMIT 1) s ON TRUE
 WHERE NOT EXISTS (SELECT 1 FROM product_discounts d WHERE d.shop_id = s.id AND d.name = v.name);
 INSERT INTO product_discount_items (discount_id, product_id)
 SELECT d.id, p.id FROM (VALUES ('Инструменты недели', 'Грабли веерные'), ('Инструменты недели', 'Лейка 5 литров'), ('Тёплая зима', 'Плед флисовый'), ('Рабочее место', 'Лампа настольная')) AS v(discount, product)
 JOIN product_discounts d ON d.name = v.discount JOIN products p ON p.name = v.product AND p.shop_id = d.shop_id
 ON CONFLICT DO NOTHING;

 -- Подборки на витрине
 INSERT INTO shop_collections (shop_id, name, description, cover_image_url)
 SELECT s.id, v.name, v.descr, v.cover
 FROM (VALUES
  ('garden@shop.test', 'Готовимся к сезону', 'Инструменты и семена для старта дачного сезона', '/images/storefront/tomato-seeds.jpg'),
  ('home@shop.test', 'Для тёплого вечера', 'Плед, свеча и кружка чая', '/images/storefront/studio.webp'),
  ('tech@shop.test', 'Для работы дома', 'Свет и звук для рабочего места', '/images/demo/lamp.svg')
 ) AS v(seller, name, descr, cover)
 JOIN LATERAL (SELECT s.id FROM shops s JOIN users u ON u.id = s.owner_id WHERE u.email = v.seller ORDER BY s.id LIMIT 1) s ON TRUE
 WHERE NOT EXISTS (SELECT 1 FROM shop_collections c WHERE c.shop_id = s.id AND c.name = v.name);
 INSERT INTO shop_collection_items (collection_id, product_id, sort_order)
 SELECT c.id, p.id, v.pos FROM (VALUES
  ('Готовимся к сезону', 'Секатор профессиональный', 0), ('Готовимся к сезону', 'Набор семян томатов', 1), ('Готовимся к сезону', 'Перчатки садовые', 2),
  ('Для тёплого вечера', 'Плед флисовый', 0), ('Для тёплого вечера', 'Свеча ароматическая', 1), ('Для тёплого вечера', 'Кружка керамическая', 2),
  ('Для работы дома', 'Лампа настольная', 0), ('Для работы дома', 'Наушники беспроводные', 1)
 ) AS v(collection, product, pos)
 JOIN shop_collections c ON c.name = v.collection JOIN products p ON p.name = v.product AND p.shop_id = c.shop_id
 ON CONFLICT DO NOTHING;

 -- Отзывы: только от покупателей с доставленным заказом. Один ждёт модерации.
 INSERT INTO reviews (product_id, user_id, rating, body, status, created_at)
 SELECT p.id, u.id, v.rating, v.body, v.status, now() - make_interval(hours => v.hours)
 FROM (VALUES
  ('Секатор профессиональный', 'buyer@shop.test', 5, 'Режет легко, ручка удобно лежит в руке. Подрезала смородину за полчаса.', 'published', 200),
  ('Секатор профессиональный', 'olga.demo@shop.test', 4, 'Хороший секатор, но первые дни пружина была туговата.', 'published', 150),
  ('Секатор профессиональный', 'ivan.demo@shop.test', 5, 'Взял два, себе и родителям. Срез ровный, ветки не мнёт.', 'published', 60),
  ('Плед флисовый', 'buyer@shop.test', 5, 'Мягкий и тёплый, после стирки не полинял.', 'published', 120),
  ('Плед флисовый', 'olga.demo@shop.test', 5, 'Заказала второй для гостиной, цвет как на картинке.', 'published', 100),
  ('Плед флисовый', 'ivan.demo@shop.test', 3, 'Плед хороший, но хотелось бы размер побольше.', 'published', 40),
  ('Наушники беспроводные', 'olga.demo@shop.test', 4, 'Звук чистый, сидят удобно. Чехла в комплекте не хватает.', 'published', 90),
  ('Наушники беспроводные', 'ivan.demo@shop.test', 5, 'Слушаю весь рабочий день, уши не устают.', 'published', 50),
  ('Перчатки садовые', 'buyer@shop.test', 4, 'Плотные, руки остаются чистыми. Немного великоваты.', 'published', 180),
  ('Лампа настольная', 'ivan.demo@shop.test', 5, 'Светит ровно, плафон держит положение.', 'pending', 12)
 ) AS v(product, email, rating, body, status, hours)
 JOIN users u ON u.email = v.email
 JOIN LATERAL (SELECT p.id FROM products p JOIN order_items i ON i.product_id = p.id JOIN orders o ON o.id = i.order_id
               WHERE p.name = v.product AND o.buyer_id = u.id AND o.status = 'delivered' LIMIT 1) p ON TRUE
 ON CONFLICT (product_id, user_id) DO NOTHING;

 INSERT INTO buyer_addresses (user_id, method, address, is_default)
 SELECT id, 'courier', 'Екатеринбург, ул. Ленина, 1', TRUE FROM users u WHERE email = 'buyer@shop.test'
 AND NOT EXISTS (SELECT 1 FROM buyer_addresses a WHERE a.user_id = u.id);
 INSERT INTO favorites (user_id, product_id)
 SELECT u.id, p.id FROM users u JOIN products p ON p.name IN ('Кружка керамическая', 'Лампа настольная') AND p.sku LIKE 'DEMO-%'
 WHERE u.email = 'buyer@shop.test' ON CONFLICT DO NOTHING;

 -- Посещения за неделю для воронки в аналитике продавца.
 INSERT INTO shop_events (shop_id, session_id, event, event_date, created_at)
 SELECT s.id, md5(s.id || '-demo-' || n)::uuid, e.event, (now() - make_interval(hours => n * 4))::date, now() - make_interval(hours => n * 4)
 FROM shops s JOIN users u ON u.id = s.owner_id CROSS JOIN generate_series(1, 40) n
 CROSS JOIN (VALUES ('view', 1), ('cart', 3), ('checkout', 5), ('created', 8)) AS e(event, every)
 WHERE u.email IN ('garden@shop.test', 'home@shop.test', 'tech@shop.test') AND s.status = 'approved' AND n % e.every = 0
 ON CONFLICT DO NOTHING;

 INSERT INTO moderation_records (shop_id, moderator_id, decision)
 SELECT s.id, (SELECT id FROM users WHERE email = 'admin@shop.test'), 'approved' FROM shops s JOIN users u ON u.id = s.owner_id
 WHERE u.email = 'tech@shop.test' AND s.status = 'approved' AND NOT EXISTS (SELECT 1 FROM moderation_records m WHERE m.shop_id = s.id);
END $$;
