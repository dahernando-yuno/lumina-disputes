# Lumina Travel Dispute Intelligence API

## Overview

Lumina Travel Dispute Intelligence is a real-time chargeback analytics API built for Southeast Asia travel operations. The system was built to address a sharp spike in chargeback rates -- from a baseline of 0.4% to 2.1% -- across four payment processors serving travel bookings in the region. When chargebacks cross the 1% threshold, processors impose fines and may ultimately terminate merchant accounts; at 2.1%, the situation demands immediate operational visibility.

The API ingests dispute data from four heterogeneous payment processors (JSON webhooks, CSV exports, plain-text email notifications, and JSON polling responses), normalizes it into a unified data model, and exposes 16 endpoints spanning CRUD operations, eight analytics aggregations, a composite dashboard, an alert engine with four configurable rules, and a heuristic win-rate predictor. Every response follows a consistent envelope format with metadata, applied filters, and request IDs.

The entire system runs as a single Go binary with no external dependencies -- no database, no message queue, no configuration files. It seeds 520+ deterministic chargebacks on startup so that every endpoint returns meaningful data from the first request.

## Quick Start

```bash
go run ./cmd/server
# Server starts on :8080 with 520+ seeded chargebacks
# Open http://localhost:8080/docs for Swagger UI
```

The server prints its URL on startup. Hit the health endpoint to verify:

```bash
curl http://localhost:8080/health
# {"status":"ok","chargebacks":520}
```

## API Endpoints

| # | Method | Path | Description |
|---|--------|------|-------------|
| 1 | GET | `/health` | Health check with chargeback count |
| 2 | POST | `/api/v1/ingest/{format}` | Ingest chargebacks from a processor |
| 3 | GET | `/api/v1/chargebacks` | List chargebacks with optional filters |
| 4 | GET | `/api/v1/chargebacks/{id}` | Get a single chargeback by ID |
| 5 | GET | `/api/v1/analytics/reason-codes` | Top reason codes by count |
| 6 | GET | `/api/v1/analytics/trends` | Chargeback trends over time (daily/weekly) |
| 7 | GET | `/api/v1/analytics/by-processor` | Chargebacks grouped by processor |
| 8 | GET | `/api/v1/analytics/repeat-offenders` | Customers with multiple disputes |
| 9 | GET | `/api/v1/analytics/high-risk-routes` | Routes with above-average dispute rates |
| 10 | GET | `/api/v1/analytics/route-spikes` | Routes with recent dispute spikes |
| 11 | GET | `/api/v1/analytics/win-rates` | Win rates by reason category |
| 12 | GET | `/api/v1/analytics/status-summary` | Status breakdown across all chargebacks |
| 13 | GET | `/api/v1/dashboard` | Composite dashboard with KPIs |
| 14 | GET | `/api/v1/alerts` | List active alerts |
| 15 | POST | `/api/v1/alerts/evaluate` | Evaluate all alert rules now |
| 16 | POST | `/api/v1/predict/win-rate` | Predict win rate for a dispute |

All list and analytics endpoints wrap responses in a generic envelope:

```json
{
  "data": [...],
  "meta": { "total": 520, "filtered": 87, "request_id": "a1b2c3d4e5f6a7b8" },
  "filters_applied": { "processor": "processor_a" }
}
```

## Data Model

The core `Chargeback` struct represents a normalized dispute record:

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Unique chargeback identifier (e.g. `cb-SEED-0001`) |
| `transaction_id` | string | Original transaction ID (used for deduplication) |
| `amount` | float64 | Dispute amount |
| `currency` | string | Currency code (`USD`, `SGD`, `THB`, `PHP`, `MYR`) |
| `reason_code` | string | Processor-specific reason code (e.g. `10.4`, `4837`) |
| `reason_category` | string | Normalized category: `fraud`, `authorization_error`, `processing_error`, `consumer_dispute` |
| `filing_date` | time | When the dispute was filed |
| `dispute_deadline` | time | Deadline for merchant response |
| `processor_id` | string | Originating processor (`processor_a` through `processor_d`) |
| `origin_city` | string | Travel route origin |
| `destination_city` | string | Travel route destination |
| `booking_date` | time | Original booking date |
| `customer_id` | string | Customer identifier |
| `status` | string | Current state: `open`, `won`, `lost`, `under_review` |
| `card_network` | string | Card network: `visa`, `mastercard`, `amex`, `discover` |
| `description` | string | Human-readable dispute description |

## Ingestion Formats

The API accepts chargeback data from four payment processors, each with a different wire format:

| Processor | Format Key | Content Type | Description |
|-----------|-----------|--------------|-------------|
| StripeGateway (A) | `processor_a` | `application/json` | JSON webhook payload with array of dispute objects |
| AsiaPay (B) | `processor_b` | `text/csv` | CSV file with header row |
| TravelSecure (C) | `processor_c` | `text/plain` | Plain-text email body, one dispute per block |
| GlobalPayments (D) | `processor_d` | `application/json` | JSON polling response with nested records |

Example -- ingest JSON from Processor A:

```bash
curl -X POST http://localhost:8080/api/v1/ingest/processor_a \
  -H "Content-Type: application/json" \
  -d '[{
    "dispute_id": "disp-NEW-001",
    "amount_cents": 19999,
    "currency": "USD",
    "reason": {"code": "10.4", "description": "Fraud — card-absent environment"},
    "transaction": {"id": "txn-NEW-001", "booking_date": "2025-12-20"},
    "booking": {"origin": "Bangkok", "destination": "Singapore"},
    "customer_id": "cust-999",
    "filing_date": "2026-01-15T10:00:00Z",
    "dispute_deadline": "2026-03-15T10:00:00Z",
    "status": "open",
    "card_network": "visa"
  }]'
```

Example -- ingest CSV from Processor B:

```bash
curl -X POST http://localhost:8080/api/v1/ingest/processor_b \
  -H "Content-Type: text/csv" \
  -d 'dispute_id,transaction_id,amount,currency,reason_code,filing_date,dispute_deadline,origin_city,destination_city,booking_date,customer_id,status,card_network
disp-CSV-001,txn-CSV-001,250.00,SGD,4837,2026-01-10,2026-03-10,Singapore,Manila,2025-12-01,cust-500,open,mastercard'
```

## Analytics

- **Reason Codes** (`/analytics/reason-codes`): Returns the top N reason codes ranked by occurrence count, with total disputed amount per code. Supports `limit` parameter and all common filters.
- **Trends** (`/analytics/trends`): Time-series of chargeback counts and amounts grouped by day or ISO week. Use `granularity=weekly` for weekly rollups.
- **By Processor** (`/analytics/by-processor`): Aggregates dispute counts, total amounts, and chargeback rates per processor.
- **Repeat Offenders** (`/analytics/repeat-offenders`): Identifies customers with at least `min_disputes` (default 3) chargebacks. Returns dispute count, total amount, and the distinct set of reason codes per customer.
- **High-Risk Routes** (`/analytics/high-risk-routes`): Lists all origin-destination routes with their dispute count and a multiplier comparing each route's rate to the platform average.
- **Route Spikes** (`/analytics/route-spikes`): Compares dispute volumes in a recent window (default 30 days) against a prior window (default 30 days) and returns routes with positive change percentages, sorted by spike severity.
- **Win Rates** (`/analytics/win-rates`): Groups resolved (won/lost) chargebacks by reason category and computes win rate percentages.
- **Status Summary** (`/analytics/status-summary`): Breaks down all chargebacks by status with count and percentage.

## Alert Rules

The alert engine evaluates four rules, each producing alerts with severity levels and suggested actions:

| Rule | Type | Threshold | Severity | Description |
|------|------|-----------|----------|-------------|
| Rate Threshold | `rate_threshold` | 1.5% chargeback rate | Critical | Fires when overall chargebacks / total transactions exceeds 1.5% |
| Repeat Offender | `repeat_offender` | 3+ disputes per customer | High | Fires for each customer with 3 or more chargebacks |
| Route Spike | `route_spike` | 100% increase | High | Fires when a route's dispute count doubles between the prior and recent 30-day windows |
| Deadline Approaching | `deadline_approaching` | 48 hours | Critical | Fires for open chargebacks whose response deadline is within 48 hours |

Trigger evaluation on demand:

```bash
curl -X POST http://localhost:8080/api/v1/alerts/evaluate
```

## Win Rate Prediction

The `/api/v1/predict/win-rate` endpoint uses a heuristic predictor that estimates the likelihood of winning a dispute based on three factors:

1. **Reason Category**: Fraud disputes are hardest to win (-20%), processing errors are most winnable (+15%), authorization errors are moderate (+10%), and consumer disputes are slightly favorable (+5%).
2. **Customer History**: Repeat offenders with 4+ prior disputes reduce win rate (-10%), while first-time disputes increase it (+10%).
3. **Dispute Amount**: High-value disputes over $1,000 receive more scrutiny and reduce the estimated win rate (-5%).

The base win rate starts at 50% and is adjusted by these factors, clamped to the 5%-95% range. Confidence is derived from the depth of customer history: high (6+ prior disputes), medium (1-5 prior), low (no history).

## Testing

```bash
go test ./...
```

All tests are table-driven and use real store instances (no mocks). The test suite covers ingestion parsing for all four processor formats, store CRUD and aggregation queries, alert rule evaluation, prediction heuristics, and HTTP handler integration.

## Demo

```bash
# Start server in one terminal
go run ./cmd/server

# Run demo in another
bash scripts/demo.sh
```

The demo script exercises all 16 endpoints with curl commands and prints the results.

## Architecture

```
cmd/server/main.go          Entry point: wires dependencies, seeds data, starts HTTP server
docs/
  openapi.yaml              OpenAPI 3.0 specification
  swagger.go                Swagger UI and spec HTTP handlers
internal/
  models/chargeback.go      Core domain types: Chargeback, Alert, WinRatePrediction
  store/store.go            Thread-safe in-memory store with indexed queries and aggregations
  ingestion/
    parser.go               Parser interface and reason code mapping
    processor_a.go           StripeGateway JSON parser
    processor_b.go           AsiaPay CSV parser
    processor_c.go           TravelSecure plain-text parser
    processor_d.go           GlobalPayments JSON parser
    service.go              Ingestion orchestrator (parse + store)
  api/
    server.go               chi router setup with all 16 routes
    middleware.go            Recovery, logging, CORS, content-type middleware
    response.go             Generic Envelope[T] response wrapper
    filter.go               Query parameter parsing into QueryFilter
    handlers_ingest.go      POST /ingest/{format}
    handlers_chargebacks.go GET /chargebacks, GET /chargebacks/{id}
    handlers_analytics.go   All 8 analytics endpoints + dashboard
    handlers_alerts.go      GET /alerts, POST /alerts/evaluate
    handlers_predict.go     POST /predict/win-rate
  alerts/
    engine.go               Alert engine that runs rules against the store
    rules.go                Four alert rule implementations
  prediction/
    predictor.go            Predictor interface + HeuristicPredictor
scripts/
  seed.go                   Deterministic seed data generator (520+ chargebacks)
```

The dependency graph flows strictly downward: `cmd/server` -> `api` -> `{ingestion, alerts, prediction}` -> `store` -> `models`. No package imports a sibling; all cross-cutting concerns flow through interfaces or the store.

## Design Decisions

- **In-memory store**: No database dependency means zero setup, instant startup, and sub-millisecond queries. The store uses `sync.RWMutex` for thread safety and maintains secondary indexes (by customer, processor, route, reason category, and status) for fast filtered lookups.
- **chi router**: Zero transitive dependencies and fully `net/http`-compatible. Provides clean URL parameter extraction and middleware chaining without framework lock-in.
- **Interface-based design**: `Parser`, `Predictor`, and alert `Rule` are all interfaces. New processors, ML models, or alert conditions can be added without modifying existing code.
- **Table-driven tests with real stores**: Tests use actual `store.Store` instances rather than mocks, exercising the full code path from HTTP request to store query. Table-driven patterns make it straightforward to add new test cases.
- **Deterministic seed data**: The seed generator uses a fixed random seed (`rand.NewSource(42)`) so every run produces identical data. This makes tests reproducible, demos consistent, and debugging predictable.
- **Generic response envelope**: The `Envelope[T]` type provides a uniform API surface -- every response has `data`, `meta` (with total/filtered/request_id), `filters_applied`, and `error` fields regardless of the endpoint.

## Reflection

### Trade-offs

- **In-memory storage** delivers fast reads and zero ops burden, but data is lost on restart. Acceptable for a prototype; a production system would need PostgreSQL or similar.
- **Heuristic prediction** is transparent and debuggable -- every factor is a human-readable string. However, it cannot learn from outcomes the way a trained ML model would.
- **Synthetic seed data** guarantees reproducibility and lets every endpoint return useful results out of the box, but it does not capture the messy edge cases of real processor data.

### What Would Change at Scale

- **Persistent storage**: Migrate the store interface to PostgreSQL or ClickHouse for durability, concurrent writes, and larger-than-memory datasets.
- **Real ML model**: Replace the heuristic predictor with a trained model (e.g., gradient-boosted trees) that learns from historical win/loss outcomes.
- **Streaming ingestion**: Move from synchronous HTTP ingestion to Kafka or SQS consumers for higher throughput and back-pressure handling.
- **Webhook callbacks**: Instead of polling `/alerts`, push alert notifications to Slack, PagerDuty, or merchant webhook endpoints.
- **Authentication and rate limiting**: Add API key auth, JWT validation, and per-client rate limits before exposing to external consumers.

### What Went Well

- **Clean separation of concerns**: Each package has a single responsibility, and the dependency graph has no cycles. Adding a new processor or alert rule is a self-contained change.
- **Comprehensive test coverage**: Table-driven tests cover happy paths, edge cases (duplicates, unknown formats, empty stores), and all aggregation logic against real store instances.
- **Consistent API design**: The generic envelope, shared filter parameters, and uniform error format mean clients can write one response parser for all 16 endpoints.
