#!/usr/bin/env bash
# Сквозная проверка API. Нужны curl и jq. Запуск: bash scripts/smoke.sh
# Шаг оплаты выполняется, только если API запущен с CLOUDPAYMENTS_PUBLIC_DEMO=true.
set -euo pipefail
for c in curl jq; do
  command -v "$c" >/dev/null || { echo "Нужна утилита $c: sudo apt install $c"; exit 1; }
done
API=${API:-http://localhost:8080}

# call МЕТОД ПУТЬ ОЖИДАЕМЫЙ_КОД [JSON] [заголовок] — печатает тело ответа, падает при другом коде.
call() {
  local method=$1 path=$2 want=$3 data=${4:-} header=${5:-}
  local args=(-s -o /tmp/smoke_body -w '%{http_code}' -X "$method" -H 'Content-Type: application/json')
  [[ -n $header ]] && args+=(-H "$header")
  [[ -n $data ]] && args+=(-d "$data")
  local code
  code=$(curl "${args[@]}" "$API$path")
  if [[ $code != "$want" ]]; then
    echo "FAIL: $method $path → $code (ожидали $want)" >&2
    cat /tmp/smoke_body >&2; echo >&2
    exit 1
  fi
  cat /tmp/smoke_body
}

echo "== health"
call GET /health 200 | jq -c .

echo "== вход селлера"
TOKEN=$(call POST /api/auth/login 200 '{"email":"garden@shop.test","password":"seller12345"}' | jq -r .token)
AUTH="Authorization: Bearer $TOKEN"
echo "token: ${TOKEN:0:20}..."

echo "== мой магазин"
call GET /api/shop 200 "" "$AUTH" | jq -c '{id, name, status}'
echo "== роль: seller → admin (ожидаем 403)"
call GET /api/admin/users 403 "" "$AUTH" >/dev/null && echo 403

echo "== каталог (без аккаунта)"
call GET "/api/catalog/products?limit=3" 200 | jq -c '{total, names: [.items[].name]}'

echo "== создать товар"
PID=$(call POST /api/seller/products 201 \
  '{"name":"Тестовая лопата","price":1200,"stock":5,"category_id":5,"images":["https://placehold.co/600"],"attributes":[{"name":"Материал","value":"сталь"}]}' \
  "$AUTH" | jq -r .id)
echo "product id: $PID"

echo "== ИИ: описание и цена"
call POST /api/ai/description 200 "{\"product_id\":$PID}" "$AUTH" | jq -c '{provider}'
call POST /api/ai/price 200 "{\"product_id\":$PID}" "$AUTH" | jq -c '{provider, suggested_price}'

echo "== заказ покупателя (без аккаунта)"
ORDER=$(call POST /api/orders 201 '{
  "customer_name":"Тест Покупатель","customer_phone":"+79990000000","customer_email":"buyer@example.com",
  "delivery_address":"Екатеринбург, ул. Тестовая, 1",
  "items":[{"product_id":1,"quantity":1}]}')
echo "$ORDER" | jq -c '.orders[] | {id, number, total_amount, status}'
NUM=$(echo "$ORDER" | jq -r '.orders[0].number'); OID=$(echo "$ORDER" | jq -r '.orders[0].id')

echo "== отслеживание заказа"
call GET "/api/orders/$NUM?email=buyer@example.com" 200 | jq -c '{number, status, payment_status}'

echo "== демо-оплата"
CODE=$(curl -s -o /tmp/smoke_body -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
  -d "{\"email\":\"buyer@example.com\",\"transaction_id\":\"$(date +%s)\"}" "$API/api/orders/$NUM/payment/demo-complete")
case $CODE in
  200) jq -c . /tmp/smoke_body ;;
  404|405) echo "пропуск: демо-оплата выключена (CLOUDPAYMENTS_PUBLIC_DEMO=false)" ;;
  *) echo "FAIL: demo-complete → $CODE" >&2; cat /tmp/smoke_body >&2; exit 1 ;;
esac

echo "== селлер: new → assembling"
call PATCH "/api/seller/orders/$OID/status" 200 '{"status":"assembling"}' "$AUTH" | jq -c '{number,status,payment_status}'

echo "== аналитика"
call GET "/api/seller/analytics?days=30" 200 "" "$AUTH" | jq -c 'keys'

echo "== админ: модерация"
ATOKEN=$(call POST /api/auth/login 200 '{"email":"admin@shop.test","password":"admin12345"}' | jq -r .token)
call GET /api/admin/moderation/products 200 "" "Authorization: Bearer $ATOKEN" | jq -c '[.[] | {id,name,status}]'

echo "OK"
