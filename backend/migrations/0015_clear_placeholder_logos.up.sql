-- Убираем исходные логотипы-заглушки; загруженные продавцами изображения сохраняются.
UPDATE shops
SET logo_url = ''
WHERE owner_id IN (SELECT id FROM users WHERE email = 'garden@shop.test')
  AND logo_url = 'https://placehold.co/200x200?text=Garden';

UPDATE shops
SET logo_url = ''
WHERE owner_id IN (SELECT id FROM users WHERE email = 'home@shop.test')
  AND logo_url = 'https://placehold.co/200x200?text=Home';
