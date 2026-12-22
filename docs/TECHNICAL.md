# Техническая документация

## Состав

| Часть | Технологии | Папка |
|---|---|---|
| API | Go 1.22, chi, pgx, JWT | `backend/` |
| База | PostgreSQL 16 | `backend/migrations/` |
| Сайт | Next.js 16, React 19, TypeScript, Tailwind | `frontend/` |
| Хостинг | Render (API и сайт), Neon (база), Brevo (письма) | `render.yaml`, `deploy/` |

```
Браузер → Next.js (/api/* — прокси) → Go API → PostgreSQL
                                         ├→ ИИ-провайдер (OpenAI-совместимый API)
                                         ├→ CloudPayments
                                         └→ Brevo или SMTP
```

Браузер обращается только к сайту. Токен хранится в cookie `market_session` (httpOnly), прокси `frontend/src/app/api/[...path]/route.ts` подставляет его в заголовок `Authorization`.

## Роли

| Роль | Куда попадает после входа | Что может |
|---|---|---|
| Гость | витрина | каталог, корзина, заказ без аккаунта, поиск заказа по номеру и email |
| Покупатель | `/catalog/profile` | то же и история заказов, адреса, избранное, отзывы на полученные товары |
| Продавец | `/seller/overview` | магазины, товары, склад, заказы, скидки, промокоды, подборки, аналитика, Люся |
| Администратор | `/admin/moderation` | модерация магазинов, товаров и отзывов, пользователи, настройка Люси |

Права проверяет API (`auth.RequireRole`), меню сайта лишь скрывает лишнее. Продавец видит только свои магазины; выбранный магазин передаётся в `X-Shop-ID`, и API проверяет владельца. Администратором через регистрацию стать нельзя.

## Основной сценарий

1. Продавец регистрируется. Магазин «Мой магазин» создаётся сразу в статусе `pending`.
2. Продавец заполняет профиль и отправляет товар: `pending`.
3. Администратор одобряет магазин (`approved`) и товар (`published`). В каталоге товар виден, только когда одобрены оба, он не скрыт и не удалён. Если продавец потом изменит название, описание или фото, товар вернётся в `pending` и до нового одобрения пропадёт из каталога; цена и остаток меняются без модерации. При отказе продавец видит причину в списке товаров и в карточке; причина отказа или блокировки магазина видна в «Моих магазинах».
4. Покупатель оформляет заказ. Товар резервируется в той же транзакции; если в корзине товары разных магазинов, создаётся по заказу на магазин.
5. Покупатель платит. Пока заказ не оплачен, продавец может его только отменить.
6. Продавец ведёт заказ: `new → assembling → shipped → delivered`. При отмене товар возвращается на склад, а оплата ставится на возврат.

Неоплаченный заказ отменяется автоматически через `ORDER_PAYMENT_TIMEOUT` (1 час).

## Данные

| Область | Таблицы |
|---|---|
| Доступ | `users`, `roles`, `password_reset_tokens` |
| Магазины и товары | `shops`, `categories`, `products`, `product_images`, `product_attributes`, `stock_movements`, `uploads` |
| Продвижение | `promotions` (промокоды), `product_discounts`, `shop_collections` |
| Заказы | `orders`, `order_items`, `order_status_history`, `payments`, `payment_refunds`, `checkout_requests` |
| Покупатель | `buyer_addresses`, `favorites`, `reviews`, `review_summaries` |
| ИИ | `assistant_settings`, `assistant_conversations`, `assistant_messages`, `ai_requests` |
| Служебные | `moderation_records`, `email_outbox`, `shop_events`, `schema_migrations` |

Цена со скидкой считается функцией `effective_product_price`; в `products.price` хранится исходная. Миграции применяются при старте API.

## Оплата

| Режим | Как включить | Что происходит |
|---|---|---|
| Учебный | `CLOUDPAYMENTS_PUBLIC_DEMO=true` | настоящий виджет с тестовой картой, списаний нет, сервер не сверяет платёж с банком |
| Рабочий | `CLOUDPAYMENTS_PUBLIC_ID` и `CLOUDPAYMENTS_API_SECRET` | платёж подтверждается через API и подписанные уведомления |

С ключами рабочего режима учебный отключается сам.

## Проверки

| Что | Команда |
|---|---|
| Тесты API | `cd backend && go test ./...` (тесты с базой — при `MIGRATE_TEST_DATABASE_URL` и `PAYMENT_TEST_DATABASE_URL`) |
| Сценарий целиком | `bash backend/scripts/scenario.sh` |
| Основные методы | `bash backend/scripts/smoke.sh` |
| Живая версия | `bash backend/scripts/live_check.sh` |
| Качество ИИ | [AI_QUALITY.md](AI_QUALITY.md) |
| Сайт | `cd frontend && npm run lint && npm run typecheck && npm run build` |

Методы API описаны в Swagger: `/docs` на адресе API. Все переменные окружения — в [backend/README.MD](../backend/README.MD), выкладка — в [deploy/README.md](../deploy/README.md).
