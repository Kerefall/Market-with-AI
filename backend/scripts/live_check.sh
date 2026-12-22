#!/usr/bin/env bash
# Стабильность живой версии: несколько кругов запросов только на чтение, данные не меняются.
#   WEB=https://market-web.onrender.com API=https://market-api.onrender.com ROUNDS=20 bash scripts/live_check.sh
set -uo pipefail
API=${API:-http://localhost:8080}; WEB=${WEB:-}; ROUNDS=${ROUNDS:-10}; PAUSE=${PAUSE:-1}
URLS=("$API/health" "$API/api/catalog/products?limit=20" "$API/api/catalog/products?q=секатор&sort=price_asc" "$API/api/catalog/categories")
[[ -n $WEB ]] && URLS+=("$WEB/login" "$WEB/catalog/home" "$WEB/api/catalog/products?limit=5")
echo "Прогрев (бесплатный Render просыпается около минуты)..."
for u in "$API/health" ${WEB:+"$WEB/login"}; do
  echo "  $u → $(curl -s -m 120 -o /dev/null -w '%{http_code} за %{time_total} с' "$u")"
done
total=0; failed=0; times=$(mktemp); trap 'rm -f "$times"' EXIT
for ((i = 1; i <= ROUNDS; i++)); do
  for u in "${URLS[@]}"; do
    read -r code t <<<"$(curl -s -m 30 -o /dev/null -w '%{http_code} %{time_total}' "$u")"
    total=$((total + 1)); echo "$t" >>"$times"
    [[ $code == 200 ]] || { failed=$((failed + 1)); echo "  круг $i: $u → $code"; }
  done
  sleep "$PAUSE"
done
p95=$(LC_ALL=C sort -n "$times" | awk '{a[NR]=$1} END{i=int(NR*0.95); if(i<1)i=1; print a[i]}')
echo "Запросов: $total, ошибок: $failed, 95% ответов быстрее ${p95} с"
[[ $failed == 0 ]]
