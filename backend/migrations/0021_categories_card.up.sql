-- Больше категорий для продавцов. Пустые категории на витрине не показываются.
INSERT INTO categories (name)
SELECT v.name FROM (VALUES
  (1, 'Обувь'), (2, 'Аксессуары'), (3, 'Красота и здоровье'), (4, 'Детские товары'), (5, 'Игрушки'),
  (6, 'Спорт и отдых'), (7, 'Книги и канцелярия'), (8, 'Хобби и творчество'), (9, 'Зоотовары'),
  (10, 'Продукты'), (11, 'Автотовары'), (12, 'Мебель'), (13, 'Бытовая техника')) v(pos, name)
WHERE NOT EXISTS (SELECT 1 FROM categories c WHERE lower(c.name) = lower(v.name))
ORDER BY v.pos;

INSERT INTO categories (name, parent_id)
SELECT v.name, (SELECT min(id) FROM categories WHERE name = v.parent)
FROM (VALUES
  (1, 'Посуда', 'Дом и сад'), (2, 'Текстиль', 'Дом и сад'), (3, 'Освещение', 'Дом и сад'),
  (4, 'Женская одежда', 'Одежда'), (5, 'Мужская одежда', 'Одежда'),
  (6, 'Наушники и колонки', 'Электроника'), (7, 'Аксессуары для телефонов', 'Электроника'),
  (8, 'Антистресс-игрушки', 'Игрушки'), (9, 'Мягкие игрушки', 'Игрушки'), (10, 'Настольные игры', 'Игрушки')) v(pos, name, parent)
WHERE NOT EXISTS (SELECT 1 FROM categories c WHERE lower(c.name) = lower(v.name))
ORDER BY v.pos;

ALTER TABLE ai_requests DROP CONSTRAINT ai_requests_type_check;
ALTER TABLE ai_requests ADD CONSTRAINT ai_requests_type_check CHECK(type IN ('description','price','chat','photo','card','shop'));
