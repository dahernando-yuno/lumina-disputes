#!/bin/bash
# Lumina Dispute Intelligence API - Demo Script
# Start the server first: go run ./cmd/server

set -e

BASE_URL="${BASE_URL:-http://localhost:8080}"

echo "=== Lumina Dispute Intelligence API Demo ==="
echo "Base URL: $BASE_URL"
echo ""

# Health
echo "--- 1. Health Check ---"
curl -s "$BASE_URL/health" | python3 -m json.tool
echo ""

# Ingest processor_a
echo "--- 2. Ingest Processor A (JSON webhook) ---"
curl -s -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" \
  -d @testdata/processor_a.json | python3 -m json.tool
echo ""

# Ingest processor_b
echo "--- 3. Ingest Processor B (CSV batch) ---"
curl -s -X POST "$BASE_URL/api/v1/ingest/processor_b" \
  -H "Content-Type: text/csv" \
  -d @testdata/processor_b.csv | python3 -m json.tool
echo ""

# Ingest processor_c
echo "--- 4. Ingest Processor C (email text) ---"
curl -s -X POST "$BASE_URL/api/v1/ingest/processor_c" \
  -H "Content-Type: text/plain" \
  -d @testdata/processor_c.txt | python3 -m json.tool
echo ""

# Ingest processor_d
echo "--- 5. Ingest Processor D (JSON polling) ---"
curl -s -X POST "$BASE_URL/api/v1/ingest/processor_d" \
  -H "Content-Type: application/json" \
  -d @testdata/processor_d.json | python3 -m json.tool
echo ""

# List chargebacks
echo "--- 6. List Chargebacks ---"
curl -s "$BASE_URL/api/v1/chargebacks?currency=USD" | python3 -m json.tool
echo ""

# Get single chargeback (use a seed ID)
echo "--- 7. Get Chargeback by ID ---"
curl -s "$BASE_URL/api/v1/chargebacks/cb-SEED-0001" | python3 -m json.tool
echo ""

# Analytics
echo "--- 8. Top Reason Codes ---"
curl -s "$BASE_URL/api/v1/analytics/reason-codes?limit=5" | python3 -m json.tool
echo ""

echo "--- 9. Trends (daily) ---"
curl -s "$BASE_URL/api/v1/analytics/trends?granularity=daily" | python3 -m json.tool
echo ""

echo "--- 10. By Processor ---"
curl -s "$BASE_URL/api/v1/analytics/by-processor" | python3 -m json.tool
echo ""

echo "--- 11. Repeat Offenders ---"
curl -s "$BASE_URL/api/v1/analytics/repeat-offenders?min_disputes=3" | python3 -m json.tool
echo ""

echo "--- 12. High Risk Routes ---"
curl -s "$BASE_URL/api/v1/analytics/high-risk-routes" | python3 -m json.tool
echo ""

echo "--- 13. Route Spikes ---"
curl -s "$BASE_URL/api/v1/analytics/route-spikes?recent_days=90&prior_days=90" | python3 -m json.tool
echo ""

echo "--- 14. Win Rates ---"
curl -s "$BASE_URL/api/v1/analytics/win-rates" | python3 -m json.tool
echo ""

echo "--- 15. Status Summary ---"
curl -s "$BASE_URL/api/v1/analytics/status-summary" | python3 -m json.tool
echo ""

echo "--- 16. Dashboard ---"
curl -s "$BASE_URL/api/v1/dashboard" | python3 -m json.tool
echo ""

# Alerts
echo "--- 17. Evaluate Alerts ---"
curl -s -X POST "$BASE_URL/api/v1/alerts/evaluate" | python3 -m json.tool
echo ""

echo "--- 18. List Alerts ---"
curl -s "$BASE_URL/api/v1/alerts" | python3 -m json.tool
echo ""

# Predict
echo "--- 19. Predict Win Rate ---"
curl -s -X POST "$BASE_URL/api/v1/predict/win-rate" \
  -H "Content-Type: application/json" \
  -d '{
    "id": "cb-predict-demo",
    "transaction_id": "txn-predict-demo",
    "amount": 350.00,
    "currency": "USD",
    "reason_code": "4837",
    "reason_category": "fraud",
    "processor_id": "processor_a",
    "customer_id": "cust-R001",
    "status": "open"
  }' | python3 -m json.tool
echo ""

# Dedup test
echo "--- 20. Dedup Test (re-ingest processor_a) ---"
curl -s -X POST "$BASE_URL/api/v1/ingest/processor_a" \
  -H "Content-Type: application/json" \
  -d @testdata/processor_a.json | python3 -m json.tool
echo ""

echo "=== Demo Complete ==="
