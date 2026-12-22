#!/usr/bin/env bash
# Главный сценарий целиком на новых аккаунтах:
# продавец создаёт магазин и товар → админ одобряет → покупатель покупает → продавец видит и ведёт заказ.
# Нужны curl и jq, а API запущен с CLOUDPAYMENTS_PUBLIC_DEMO=true.
#   bash scripts/scenario.sh
#   API=https://market-api.onrender.com ADMIN_PASSWORD=... bash scripts/scenario.sh
# Создаёт тестовые аккаунты и заказ; в конце снимает с витрины свой товар и магазин.
set -euo pipefail
API=${API:-http://localhost:8080}
ADMIN_EMAIL=${ADMIN_EMAIL:-admin@shop.test}
ADMIN_PASSWORD=${ADMIN_PASSWORD:-admin12345}
RUN="$(date +%s)$RANDOM"
BODY=$(mktemp); trap 'rm -f "$BODY"' EXIT

# call КОД МЕТОД ПУТЬ [ТОКЕН] [JSON]
call() {
  local want=$1 method=$2 path=$3 token=${4:-} data=${5:-} code
  local args=(-s -m 90 -o "$BODY" -w '%{http_code}' -X "$method" -H 'Content-Type: application/json')
  [[ -n $token ]] && args+=(-H "Authorization: Bearer $token")
  [[ -n $data ]] && args+=(-d "$data")
  code=$(curl "${args[@]}" "$API$path") || true
  if [[ $code != "$want" ]]; then
    echo "ОШИБКА: $method $path → $code (ожидали $want): $(cat "$BODY")" >&2; exit 1
  fi
  cat "$BODY"
}
# check ОПИСАНИЕ ПОЛУЧЕНО ОЖИДАЛОСЬ
check() { [[ $2 == "$3" ]] || { echo "ОШИБКА: $1: «$2», ожидали «$3»" >&2; exit 1; }; echo "  ✓ $1"; }
login() { call 200 POST /api/auth/login "" "$(jq -nc --arg e "$1" --arg p "$2" '{email:$e,password:$p}')" | jq -r .token; }

echo "1. Продавец: регистрация, магазин, товар"
SELLER="scenario-seller-$RUN@example.com"; BUYER="scenario-buyer-$RUN@example.com"; PASS="Scenario-$RUN"
call 201 POST /api/auth/register "" "{\"email\":\"$SELLER\",\"password\":\"$PASS\",\"role\":\"seller\"}" >/dev/null
S=$(login "$SELLER" "$PASS")
check "роль продавца" "$(call 200 GET /api/me "$S" | jq -r .role)" seller
SHOP=$(call 200 PATCH /api/shop "$S" "{\"name\":\"Проверка $RUN\",\"description\":\"Тестовый магазин\"}" | jq -r .id)
check "профиль магазина сохранён" "$(call 200 GET /api/shop "$S" | jq -r .name)" "Проверка $RUN"
CAT=$(call 200 GET /api/catalog/categories | jq -r '.[0].id')
P=$(call 201 POST /api/seller/products "$S" "{\"name\":\"Товар $RUN\",\"description\":\"Проверка сценария\",\"price\":1000,\"stock\":5,\"category_id\":$CAT,\"attributes\":[{\"name\":\"Цвет\",\"value\":\"синий\"}]}" | jq -r .id)
call 404 GET "/api/catalog/products/$P" >/dev/null; echo "  ✓ до одобрения товара нет в каталоге"
call 403 POST "/api/admin/products/$P/moderate" "$S" '{"decision":"published"}' >/dev/null; echo "  ✓ продавец не может одобрить себя сам"

echo "2. Администратор: одобрение"
A=$(login "$ADMIN_EMAIL" "$ADMIN_PASSWORD")
cleanup() { call 200 PATCH "/api/admin/shops/$SHOP/status" "$A" '{"status":"blocked","reason":"Проверка завершена"}' >/dev/null || true; rm -f "$BODY"; }
trap cleanup EXIT
call 200 POST "/api/admin/shops/$SHOP/moderate" "$A" '{"decision":"approved"}' >/dev/null
call 200 POST "/api/admin/products/$P/moderate" "$A" '{"decision":"published"}' >/dev/null
check "карточка открыта покупателю" "$(call 200 GET "/api/catalog/products/$P" | jq -r .price)" 1000

echo "3. Каталог: поиск, фильтры, сортировка"
Q="/api/catalog/products?shop_id=$SHOP"
check "категория и цена" "$(call 200 GET "$Q&category_id=$CAT&min_price=900&max_price=1100" | jq -r .total)" 1
check "цена вне диапазона" "$(call 200 GET "$Q&min_price=1001" | jq -r .total)" 0
check "поиск по названию" "$(call 200 GET "/api/catalog/products?q=$RUN" | jq -r '.items[0].id')" "$P"
check "сначала дешевле" "$(call 200 GET '/api/catalog/products?sort=price_asc&limit=100' | jq '[.items[].price] | . == sort')" true
check "сначала дороже" "$(call 200 GET '/api/catalog/products?sort=price_desc&limit=100' | jq '[.items[].price] | . == (sort | reverse)')" true

echo "4. Покупатель: регистрация, заказ, оплата"
call 201 POST /api/auth/register "" "{\"email\":\"$BUYER\",\"password\":\"$PASS\",\"role\":\"buyer\"}" >/dev/null
B=$(login "$BUYER" "$PASS")
call 401 POST /api/catalog/assistant "" "{\"shop_id\":$SHOP,\"messages\":[{\"role\":\"user\",\"text\":\"Покажи /catalog/$P\"}]}" >/dev/null; echo "  ✓ гостю помощник недоступен"
check "помощник находит товар" "$(call 200 POST /api/catalog/assistant "$B" "{\"shop_id\":$SHOP,\"messages\":[{\"role\":\"user\",\"text\":\"Покажи /catalog/$P\"}]}" | jq -r '.products[0].id')" "$P"
call 403 GET /api/seller/orders "$B" >/dev/null; echo "  ✓ кабинет продавца покупателю закрыт"
ORDER=$(call 201 POST /api/orders "$B" "{\"customer_name\":\"Проверка\",\"customer_phone\":\"+79990000000\",\"customer_email\":\"$BUYER\",\"delivery_address\":\"Екатеринбург, ул. Тестовая, 1\",\"items\":[{\"product_id\":$P,\"quantity\":2}]}")
NUM=$(jq -r '.orders[0].number' <<<"$ORDER"); OID=$(jq -r '.orders[0].id' <<<"$ORDER")
check "сумма заказа" "$(jq -r '.orders[0].total_amount' <<<"$ORDER")" 2000
check "товар зарезервирован" "$(call 200 GET "/api/catalog/products/$P" | jq -r .stock)" 3
call 409 PATCH "/api/seller/orders/$OID/status" "$S" '{"status":"assembling"}' >/dev/null; echo "  ✓ неоплаченный заказ нельзя взять в сборку"
call 200 POST "/api/orders/$NUM/payment/demo-complete" "" "{\"email\":\"$BUYER\",\"transaction_id\":\"$RUN\"}" >/dev/null

echo "5. Продавец: заказ и его статусы"
check "заказ виден продавцу и оплачен" "$(call 200 GET /api/seller/orders "$S" | jq -r ".items[] | select(.number==\"$NUM\") | .payment_status")" paid
for status in assembling shipped delivered; do
  call 200 PATCH "/api/seller/orders/$OID/status" "$S" "{\"status\":\"$status\"}" >/dev/null
done
check "покупатель видит доставку" "$(call 200 GET /api/buyer/orders "$B" | jq -r '.items[0].status')" delivered
check "выручка в аналитике" "$(call 200 GET '/api/seller/analytics?days=7' "$S" | jq -r .revenue)" 2000

echo "6. Управление товаром"
call 200 PATCH "/api/seller/products/$P" "$S" '{"price":1200}' >/dev/null
check "новая цена в каталоге" "$(call 200 GET "/api/catalog/products/$P" | jq -r .price)" 1200
check "правка названия уходит на модерацию" "$(call 200 PATCH "/api/seller/products/$P" "$S" '{"name":"Новое название"}' | jq -r .status)" pending
call 404 GET "/api/catalog/products/$P" >/dev/null; echo "  ✓ до одобрения товара нет в каталоге"
call 200 POST "/api/admin/products/$P/moderate" "$A" '{"decision":"published"}' >/dev/null
check "после одобрения товар снова в каталоге" "$(call 200 GET "/api/catalog/products/$P" | jq -r .name)" "Новое название"
call 200 POST "/api/admin/products/$P/moderate" "$A" '{"decision":"rejected","reason":"Нет фото товара"}' >/dev/null
check "продавец видит причину отказа" "$(call 200 GET "/api/seller/products/$P" "$S" | jq -r .rejection_reason)" "Нет фото товара"
call 200 PATCH "/api/seller/products/$P" "$S" '{"status":"pending"}' >/dev/null
check "после повторной отправки причины нет" "$(call 200 GET "/api/seller/products/$P" "$S" | jq -r '.rejection_reason // "нет"')" "нет"
call 200 POST "/api/admin/products/$P/moderate" "$A" '{"decision":"published"}' >/dev/null
call 200 POST "/api/seller/products/$P/hide" "$S" >/dev/null
call 404 GET "/api/catalog/products/$P" >/dev/null; echo "  ✓ скрытый товар пропал из каталога"
call 204 DELETE "/api/seller/products/$P" "$S" >/dev/null
echo "СЦЕНАРИЙ ПРОЙДЕН: $API"
