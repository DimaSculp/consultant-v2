#!/usr/bin/env bash
set -euo pipefail

BASE="${BASE_URL:-http://localhost:8080}"
EMAIL="smoke-$(date +%s)@example.test"
PASS="password123"

echo "== healthz =="
curl -sf "$BASE/healthz" | grep -q '"status":"ok"'

echo "== register =="
REG=$(curl -sf -X POST "$BASE/v1/auth/register" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASS\",\"name\":\"Smoke\"}")
TOKEN=$(echo "$REG" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
WS=$(echo "$REG" | sed -n 's/.*"workspace_id":"\([^"]*\)".*/\1/p')
test -n "$TOKEN"
test -n "$WS"

echo "== create site =="
SITE=$(curl -sf -X POST "$BASE/v1/sites" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Demo","title":"Smoke Bot"}')
SITE_ID=$(echo "$SITE" | sed -n 's/.*"site_id":"\([^"]*\)".*/\1/p')
IK=$(echo "$SITE" | sed -n 's/.*"install_key":"\([^"]*\)".*/\1/p')
test -n "$SITE_ID"
test -n "$IK"

echo "== ingest library =="
curl -sf -X POST "$BASE/v1/sites/$SITE_ID/library/text" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"title":"FAQ","content":"Мы работаем с 9 до 18. Стоимость консультации 5000 рублей."}' >/dev/null

echo "== wait for index =="
sleep 3

echo "== chat turn =="
TURN=$(curl -sf -X POST "$BASE/v1/installs/$IK/turns" \
  -H 'Content-Type: application/json' \
  -d '{"message":"Сколько стоит консультация?"}')
echo "$TURN" | grep -q '"content"'

echo "== inquiry =="
curl -sf -X POST "$BASE/v1/installs/$IK/inquiries" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Smoke","phone":"+79990001122","email":"lead@example.test"}' >/dev/null

echo "== login survives =="
curl -sf -X POST "$BASE/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASS\"}" | grep -q '"token"'

echo "SMOKE OK"
