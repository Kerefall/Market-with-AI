# Market

Платформа интернет-магазинов с ИИ-помощником «Люся»: продавец создаёт магазин и товары, администратор проверяет их, покупатель заказывает и платит.

## Запуск на своём компьютере

API, база и почта (нужен Docker). Учебная оплата включается переменной:

```bash
cd backend && CLOUDPAYMENTS_PUBLIC_DEMO=true docker compose up --build
```

Сайт (Node.js 22), в другом терминале:

```bash
cd frontend && npm ci && npm run dev
```

Сайт — http://127.0.0.1:3000, Swagger — http://localhost:8080/docs, письма — http://127.0.0.1:8025.

## Демо-аккаунты

| Роль | Email | Пароль |
|---|---|---|
| Администратор | `admin@shop.test` | `admin12345` (на живом сайте — значение `ADMIN_PASSWORD`) |
| Продавец, «Садовый уголок» | `garden@shop.test` | `seller12345` |
| Продавец, «Уютный дом» | `home@shop.test` | `seller12345` |
| Продавец, «Техника рядом» | `tech@shop.test` | `seller12345` |
| Продавец, магазин ждёт проверки | `craft@shop.test` | `seller12345` |
| Покупатель с заказами | `buyer@shop.test` | `buyer12345` |

Промокоды: `GARDEN10` («Садовый уголок», от 500 ₽), `HOME15` («Уютный дом», от 1500 ₽), `TECH5` («Техника рядом»).

## Документация

- [Техническая документация](docs/TECHNICAL.md)
- [Выкладка на Vercel или Render](deploy/README.md)
- [Проверка ИИ](docs/AI_QUALITY.md)
- [API и настройки](backend/README.MD)
