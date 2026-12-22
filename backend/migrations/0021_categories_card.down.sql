-- Категории остаются: в них уже могут лежать товары.
DELETE FROM ai_requests WHERE type IN ('card','shop');
ALTER TABLE ai_requests DROP CONSTRAINT ai_requests_type_check;
ALTER TABLE ai_requests ADD CONSTRAINT ai_requests_type_check CHECK(type IN ('description','price','chat','photo'));
