-- Удаляем только то, что никто не покупал.
DELETE FROM products p USING shops s, users u
WHERE s.id = p.shop_id AND u.id = s.owner_id AND u.email IN ('garden@shop.test', 'home@shop.test', 'tech@shop.test')
  AND p.sku IN ('DEMO-111','DEMO-112','DEMO-113','DEMO-114','DEMO-211','DEMO-212','DEMO-213','DEMO-214','DEMO-215','DEMO-216','DEMO-217','DEMO-218','DEMO-311','DEMO-312','DEMO-313','DEMO-314')
  AND NOT EXISTS (SELECT 1 FROM order_items i WHERE i.product_id = p.id);
