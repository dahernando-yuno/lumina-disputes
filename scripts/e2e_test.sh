#!/bin/bash
# Lumina Dispute Intelligence API — Comprehensive E2E Test Suite
# Runs against a live server (default http://localhost:8080)

set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PASS=0
FAIL=0
TOTAL=0

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

assert_status() {
  local test_name="$1"
  local expected="$2"
  local actual="$3"
  TOTAL=$((TOTAL + 1))
  if [ "$actual" = "$expected" ]; then
    PASS=$((PASS + 1))
    echo -e "  ${GREEN}PASS${NC} [$actual] $test_name"
  else
    FAIL=$((FAIL + 1))
    echo -e "  ${RED}FAIL${NC} [$actual != $expected] $test_name"
  fi
}

assert_json_field() {
  local test_name="$1"
  local body="$2"
  local jq_expr="$3"
  local expected="$4"
  TOTAL=$((TOTAL + 1))
  local actual
  actual=$(echo "$body" | python3 -c "import sys,json; d=json.load(sys.stdin); print($jq_expr)" 2>/dev/null || echo "__ERROR__")
  if [ "$actual" = "$expected" ]; then
    PASS=$((PASS + 1))
    echo -e "  ${GREEN}PASS${NC} $test_name (=$expected)"
  else
    FAIL=$((FAIL + 1))
    echo -e "  ${RED}FAIL${NC} $test_name (got '$actual', expected '$expected')"
  fi
}

assert_json_gte() {
  local test_name="$1"
  local body="$2"
  local jq_expr="$3"
  local min="$4"
  TOTAL=$((TOTAL + 1))
  local actual
  actual=$(echo "$body" | python3 -c "import sys,json; d=json.load(sys.stdin); print($jq_expr)" 2>/dev/null || echo "0")
  if [ "$actual" -ge "$min" ] 2>/dev/null; then
    PASS=$((PASS + 1))
    echo -e "  ${GREEN}PASS${NC} $test_name ($actual >= $min)"
  else
    FAIL=$((FAIL + 1))
    echo -e "  ${RED}FAIL${NC} $test_name (got '$actual', expected >= $min)"
  fi
}

assert_body_contains() {
  local test_name="$1"
  local body="$2"
  local substring="$3"
  TOTAL=$((TOTAL + 1))
  if echo "$body" | grep -q "$substring"; then
    PASS=$((PASS + 1))
    echo -e "  ${GREEN}PASS${NC} $test_name"
  else
    FAIL=$((FAIL + 1))
    echo -e "  ${RED}FAIL${NC} $test_name (missing: '$substring')"
  fi
}

echo "=============================================="
echo " Lumina Dispute Intelligence API — E2E Tests"
echo " Target: $BASE_URL"
echo "=============================================="
echo ""

# ===================================================================
echo -e "${YELLOW}=== 1. HEALTH CHECK ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/health")
assert_status "GET /health returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/health")
assert_json_field "health status is ok" "$BODY" "d['status']" "ok"
assert_json_gte "seed chargebacks >= 520" "$BODY" "d['chargebacks']" 520

# ===================================================================
echo ""
echo -e "${YELLOW}=== 2. INGESTION — PROCESSOR A (JSON) ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" \
  -d @testdata/processor_a.json)
assert_status "POST /ingest/processor_a returns 200" "200" "$STATUS"

BODY=$(curl -s -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" \
  -d @testdata/processor_a.json)
assert_json_field "processor_a received=3" "$BODY" "d['data']['received']" "3"
assert_json_field "processor_a duplicates (re-ingest)" "$BODY" "d['data']['duplicates']" "3"
assert_json_field "processor_a inserted=0 (dedup)" "$BODY" "d['data']['inserted']" "0"
assert_body_contains "response has request_id" "$BODY" "request_id"

# Single object (not array)
BODY=$(curl -s -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" \
  -d '{"dispute_id":"disp-SINGLE-001","amount_cents":5000,"currency":"USD","reason":{"code":"4837","description":"test"},"transaction":{"id":"txn-SINGLE-001","booking_date":"2025-12-01"},"booking":{"origin":"Bangkok","destination":"Singapore"},"customer_id":"cust-single","filing_date":"2026-01-01","dispute_deadline":"2026-03-01","status":"open","card_network":"visa"}')
assert_json_field "processor_a single object accepted" "$BODY" "d['data']['received']" "1"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 3. INGESTION — PROCESSOR B (CSV) ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/ingest/processor_b" \
  -H "Content-Type: text/csv" \
  -d @testdata/processor_b.csv)
assert_status "POST /ingest/processor_b returns 200" "200" "$STATUS"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 4. INGESTION — PROCESSOR C (plain text) ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/ingest/processor_c" \
  -H "Content-Type: text/plain" \
  -d @testdata/processor_c.txt)
assert_status "POST /ingest/processor_c returns 200" "200" "$STATUS"

BODY=$(curl -s -X POST "$BASE_URL/api/v1/ingest/processor_c" \
  -H "Content-Type: text/plain" \
  -d @testdata/processor_c.txt)
assert_json_field "processor_c dedup on re-ingest" "$BODY" "d['data']['duplicates']" "1"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 5. INGESTION — PROCESSOR D (JSON polling) ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/ingest/processor_d" \
  -H "Content-Type: application/json" \
  -d @testdata/processor_d.json)
assert_status "POST /ingest/processor_d returns 200" "200" "$STATUS"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 6. INGESTION — ERROR CASES ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/ingest/unknown_format" \
  -H "Content-Type: application/json" -d '{}')
assert_status "unknown format returns 400" "400" "$STATUS"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" -d 'NOT-JSON')
assert_status "invalid JSON returns 422" "422" "$STATUS"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" -d '')
assert_status "empty body returns 422" "422" "$STATUS"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 7. LIST CHARGEBACKS ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/chargebacks")
assert_status "GET /chargebacks returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks")
assert_body_contains "response has data array" "$BODY" '"data"'
assert_body_contains "response has meta" "$BODY" '"meta"'
assert_json_gte "total chargebacks >= 520" "$BODY" "d['meta']['total']" 520

# filters_applied is omitted (omitempty) when no filters are set — verify it appears with a filter
BODY_FILTERED=$(curl -s "$BASE_URL/api/v1/chargebacks?currency=USD")
assert_body_contains "filters_applied present when filter set" "$BODY_FILTERED" '"filters_applied"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 8. LIST CHARGEBACKS — FILTERS ===${NC}"
# ===================================================================

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?currency=USD")
assert_body_contains "filter by currency=USD" "$BODY" '"currency"'
FILTERED=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['meta']['filtered'])" 2>/dev/null || echo "0")
TOTAL_CB=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['meta']['total'])" 2>/dev/null || echo "0")
TOTAL=$((TOTAL + 1))
if [ "$FILTERED" -lt "$TOTAL_CB" ] 2>/dev/null; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} filtered ($FILTERED) < total ($TOTAL_CB)"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} filter did not reduce results (filtered=$FILTERED, total=$TOTAL_CB)"
fi

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?processor=processor_a")
assert_body_contains "filter by processor" "$BODY" '"processor_a"'

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?status=open")
assert_body_contains "filter by status=open" "$BODY" '"open"'

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?reason_category=fraud")
assert_body_contains "filter by reason_category=fraud" "$BODY" '"fraud"'

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?card_network=visa")
assert_body_contains "filter by card_network=visa" "$BODY" '"visa"'

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?limit=5")
DATA_LEN=$(echo "$BODY" | python3 -c "import sys,json; print(len(json.load(sys.stdin)['data']))" 2>/dev/null || echo "0")
TOTAL=$((TOTAL + 1))
if [ "$DATA_LEN" -le 5 ] 2>/dev/null; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} limit=5 returns <= 5 items ($DATA_LEN)"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} limit=5 returned $DATA_LEN items"
fi

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?limit=5&offset=5")
assert_body_contains "pagination with offset" "$BODY" '"data"'

# Combined filters
BODY=$(curl -s "$BASE_URL/api/v1/chargebacks?currency=USD&processor=processor_a&status=open")
assert_body_contains "combined filters work" "$BODY" '"data"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 9. GET CHARGEBACK BY ID ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/chargebacks/cb-SEED-0001")
assert_status "GET /chargebacks/cb-SEED-0001 returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/chargebacks/cb-SEED-0001")
assert_json_field "chargeback id matches" "$BODY" "d['data']['id']" "cb-SEED-0001"
assert_body_contains "has transaction_id" "$BODY" '"transaction_id"'
assert_body_contains "has amount" "$BODY" '"amount"'
assert_body_contains "has reason_code" "$BODY" '"reason_code"'
assert_body_contains "has filing_date" "$BODY" '"filing_date"'
assert_body_contains "has origin_city" "$BODY" '"origin_city"'
assert_body_contains "has card_network" "$BODY" '"card_network"'

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/chargebacks/nonexistent-id-999")
assert_status "GET nonexistent ID returns 404" "404" "$STATUS"

# Verify other seed IDs
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/chargebacks/cb-SEED-0100")
assert_status "GET /chargebacks/cb-SEED-0100 exists" "200" "$STATUS"

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/chargebacks/cb-SEED-0520")
assert_status "GET /chargebacks/cb-SEED-0520 exists" "200" "$STATUS"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 10. ANALYTICS — REASON CODES ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/reason-codes")
assert_status "GET /analytics/reason-codes returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/reason-codes?limit=5")
DATA_LEN=$(echo "$BODY" | python3 -c "import sys,json; print(len(json.load(sys.stdin)['data']))" 2>/dev/null || echo "0")
TOTAL=$((TOTAL + 1))
if [ "$DATA_LEN" -le 5 ] 2>/dev/null && [ "$DATA_LEN" -gt 0 ]; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} reason-codes limit=5 returns 1-5 items ($DATA_LEN)"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} reason-codes limit=5 returned $DATA_LEN items"
fi

assert_body_contains "has reason_code field" "$BODY" '"reason_code"'
assert_body_contains "has count field" "$BODY" '"count"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 11. ANALYTICS — TRENDS ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/trends")
assert_status "GET /analytics/trends returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/trends?granularity=daily")
assert_body_contains "daily trends has period" "$BODY" '"period"'
assert_body_contains "daily trends has count" "$BODY" '"count"'

BODY=$(curl -s "$BASE_URL/api/v1/analytics/trends?granularity=weekly")
STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/trends?granularity=weekly")
assert_status "weekly trends returns 200" "200" "$STATUS"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 12. ANALYTICS — BY PROCESSOR ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/by-processor")
assert_status "GET /analytics/by-processor returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/by-processor")
assert_body_contains "has processor_id" "$BODY" '"processor_id"'
assert_body_contains "has processor_a" "$BODY" '"processor_a"'
assert_body_contains "has processor_b" "$BODY" '"processor_b"'
assert_body_contains "has processor_c" "$BODY" '"processor_c"'
assert_body_contains "has processor_d" "$BODY" '"processor_d"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 13. ANALYTICS — REPEAT OFFENDERS ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/repeat-offenders")
assert_status "GET /analytics/repeat-offenders returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/repeat-offenders?min_disputes=3")
assert_body_contains "has customer_id" "$BODY" '"customer_id"'
assert_body_contains "has dispute_count" "$BODY" '"dispute_count"'

BODY=$(curl -s "$BASE_URL/api/v1/analytics/repeat-offenders?min_disputes=100")
DATA_LEN=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin)['data']; print(len(d) if d else 0)" 2>/dev/null || echo "999")
TOTAL=$((TOTAL + 1))
if [ "$DATA_LEN" = "0" ]; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} min_disputes=100 returns 0 offenders"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} min_disputes=100 returned $DATA_LEN (expected 0)"
fi

# ===================================================================
echo ""
echo -e "${YELLOW}=== 14. ANALYTICS — HIGH RISK ROUTES ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/high-risk-routes")
assert_status "GET /analytics/high-risk-routes returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/high-risk-routes")
assert_body_contains "has origin_city" "$BODY" '"origin_city"'
assert_body_contains "has destination_city" "$BODY" '"destination_city"'
assert_body_contains "has count" "$BODY" '"count"'
assert_body_contains "has rate_vs_platform_avg" "$BODY" '"rate_vs_platform_avg"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 15. ANALYTICS — ROUTE SPIKES ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/route-spikes")
assert_status "GET /analytics/route-spikes returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/route-spikes?recent_days=90&prior_days=90")
assert_body_contains "has data array" "$BODY" '"data"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 16. ANALYTICS — WIN RATES ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/win-rates")
assert_status "GET /analytics/win-rates returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/win-rates")
assert_body_contains "has reason_category" "$BODY" '"reason_category"'
assert_body_contains "has win_rate" "$BODY" '"win_rate"'
assert_body_contains "has won/lost counts" "$BODY" '"won"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 17. ANALYTICS — STATUS SUMMARY ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/analytics/status-summary")
assert_status "GET /analytics/status-summary returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/analytics/status-summary")
assert_body_contains "has status field" "$BODY" '"status"'
assert_body_contains "has count" "$BODY" '"count"'
assert_body_contains "has percentage" "$BODY" '"percentage"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 18. DASHBOARD ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/dashboard")
assert_status "GET /dashboard returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/dashboard")
assert_body_contains "dashboard has data" "$BODY" '"data"'
assert_body_contains "dashboard has meta" "$BODY" '"meta"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 19. ALERTS ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/alerts/evaluate")
assert_status "POST /alerts/evaluate returns 200" "200" "$STATUS"

BODY=$(curl -s -X POST "$BASE_URL/api/v1/alerts/evaluate")
assert_body_contains "evaluate has data" "$BODY" '"data"'

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/alerts")
assert_status "GET /alerts returns 200" "200" "$STATUS"

BODY=$(curl -s "$BASE_URL/api/v1/alerts")
assert_body_contains "alerts has data" "$BODY" '"data"'

# ===================================================================
echo ""
echo -e "${YELLOW}=== 20. PREDICT WIN RATE ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/predict/win-rate" \
  -H "Content-Type: application/json" \
  -d '{"id":"cb-test","transaction_id":"txn-test","amount":350.00,"currency":"USD","reason_code":"4837","reason_category":"fraud","processor_id":"processor_a","customer_id":"cust-R001","status":"open"}')
assert_status "POST /predict/win-rate returns 200" "200" "$STATUS"

BODY=$(curl -s -X POST "$BASE_URL/api/v1/predict/win-rate" \
  -H "Content-Type: application/json" \
  -d '{"id":"cb-test","transaction_id":"txn-test","amount":350.00,"currency":"USD","reason_code":"4837","reason_category":"fraud","processor_id":"processor_a","customer_id":"cust-R001","status":"open"}')
assert_body_contains "has estimated_win_rate" "$BODY" '"estimated_win_rate"'
assert_body_contains "has confidence" "$BODY" '"confidence"'
assert_body_contains "has factors" "$BODY" '"factors"'

# Invalid body
STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE_URL/api/v1/predict/win-rate" \
  -H "Content-Type: application/json" -d 'INVALID')
assert_status "predict with invalid body returns 400" "400" "$STATUS"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 21. DEDUPLICATION VERIFICATION ===${NC}"
# ===================================================================

# Ingest same data twice, verify no growth
COUNT_BEFORE=$(curl -s "$BASE_URL/health" | python3 -c "import sys,json; print(json.load(sys.stdin)['chargebacks'])")
curl -s -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" \
  -d @testdata/processor_a.json > /dev/null
COUNT_AFTER=$(curl -s "$BASE_URL/health" | python3 -c "import sys,json; print(json.load(sys.stdin)['chargebacks'])")
TOTAL=$((TOTAL + 1))
if [ "$COUNT_BEFORE" = "$COUNT_AFTER" ]; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} dedup: count unchanged after re-ingest ($COUNT_BEFORE -> $COUNT_AFTER)"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} dedup: count changed ($COUNT_BEFORE -> $COUNT_AFTER)"
fi

# ===================================================================
echo ""
echo -e "${YELLOW}=== 22. CORS HEADERS ===${NC}"
# ===================================================================

HEADERS=$(curl -s -D - -o /dev/null -X OPTIONS "$BASE_URL/api/v1/chargebacks" \
  -H "Origin: http://example.com" \
  -H "Access-Control-Request-Method: GET")

TOTAL=$((TOTAL + 1))
if echo "$HEADERS" | grep -qi "access-control"; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} CORS headers present on OPTIONS"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} CORS headers missing"
fi

# ===================================================================
echo ""
echo -e "${YELLOW}=== 23. CONTENT-TYPE HEADERS ===${NC}"
# ===================================================================

CT=$(curl -s -D - -o /dev/null "$BASE_URL/api/v1/chargebacks?limit=1" | grep -i "^content-type:" | head -1)
TOTAL=$((TOTAL + 1))
if echo "$CT" | grep -qi "application/json"; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} Content-Type is application/json"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} Content-Type: $CT"
fi

# ===================================================================
echo ""
echo -e "${YELLOW}=== 24. REQUEST ID IN ALL RESPONSES ===${NC}"
# ===================================================================

for endpoint in "chargebacks" "analytics/reason-codes" "analytics/trends" "analytics/by-processor" "analytics/status-summary" "dashboard" "alerts"; do
  BODY=$(curl -s "$BASE_URL/api/v1/$endpoint")
  TOTAL=$((TOTAL + 1))
  if echo "$BODY" | grep -q "request_id"; then
    PASS=$((PASS + 1))
    echo -e "  ${GREEN}PASS${NC} /api/v1/$endpoint has request_id"
  else
    FAIL=$((FAIL + 1))
    echo -e "  ${RED}FAIL${NC} /api/v1/$endpoint missing request_id"
  fi
done

# ===================================================================
echo ""
echo -e "${YELLOW}=== 25. ENVELOPE STRUCTURE CONSISTENCY ===${NC}"
# ===================================================================

for endpoint in "chargebacks" "analytics/reason-codes" "analytics/trends" "analytics/by-processor" "analytics/repeat-offenders" "analytics/high-risk-routes" "analytics/route-spikes" "analytics/win-rates" "analytics/status-summary" "dashboard"; do
  BODY=$(curl -s "$BASE_URL/api/v1/$endpoint")
  HAS_DATA=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print('data' in d)" 2>/dev/null || echo "False")
  HAS_META=$(echo "$BODY" | python3 -c "import sys,json; d=json.load(sys.stdin); print('meta' in d)" 2>/dev/null || echo "False")
  TOTAL=$((TOTAL + 1))
  if [ "$HAS_DATA" = "True" ] && [ "$HAS_META" = "True" ]; then
    PASS=$((PASS + 1))
    echo -e "  ${GREEN}PASS${NC} /api/v1/$endpoint has {data, meta} envelope"
  else
    FAIL=$((FAIL + 1))
    echo -e "  ${RED}FAIL${NC} /api/v1/$endpoint missing envelope (data=$HAS_DATA, meta=$HAS_META)"
  fi
done

# ===================================================================
echo ""
echo -e "${YELLOW}=== 26. SWAGGER / DOCS ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/docs")
TOTAL=$((TOTAL + 1))
if [ "$STATUS" = "200" ] || [ "$STATUS" = "301" ] || [ "$STATUS" = "302" ]; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} GET /docs returns $STATUS"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} GET /docs returns $STATUS (expected 200/301/302)"
fi

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/docs/openapi.yaml")
assert_status "GET /docs/openapi.yaml returns 200" "200" "$STATUS"

# ===================================================================
echo ""
echo -e "${YELLOW}=== 27. 404 FOR UNKNOWN ROUTES ===${NC}"
# ===================================================================

STATUS=$(curl -s -o /dev/null -w "%{http_code}" "$BASE_URL/api/v1/nonexistent")
TOTAL=$((TOTAL + 1))
if [ "$STATUS" = "404" ] || [ "$STATUS" = "405" ]; then
  PASS=$((PASS + 1))
  echo -e "  ${GREEN}PASS${NC} unknown route returns $STATUS"
else
  FAIL=$((FAIL + 1))
  echo -e "  ${RED}FAIL${NC} unknown route returns $STATUS (expected 404/405)"
fi

# ===================================================================
echo ""
echo "=============================================="
echo -e " RESULTS: ${GREEN}$PASS passed${NC}, ${RED}$FAIL failed${NC}, $TOTAL total"
echo "=============================================="

if [ "$FAIL" -gt 0 ]; then
  exit 1
fi
exit 0
