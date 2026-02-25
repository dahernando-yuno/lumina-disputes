package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dahernando/lumina-disputes/internal/alerts"
	"github.com/dahernando/lumina-disputes/internal/ingestion"
	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/prediction"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// testServer creates a new Server with a seeded store for testing.
func testServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	s := store.New()
	s.SetTotalTransactions(1000)

	// Seed test data.
	chargebacks := []models.Chargeback{
		{
			ID:              "cb-001",
			TransactionID:   "txn-001",
			Amount:          150.00,
			Currency:        "USD",
			ReasonCode:      "4837",
			ReasonCategory:  models.CategoryFraud,
			FilingDate:      time.Now().Add(-48 * time.Hour),
			DisputeDeadline: time.Now().Add(72 * time.Hour),
			ProcessorID:     "processor_a",
			OriginCity:      "New York",
			DestinationCity: "London",
			BookingDate:     time.Now().Add(-96 * time.Hour),
			CustomerID:      "cust-001",
			Status:          models.StatusOpen,
			CardNetwork:     "visa",
		},
		{
			ID:              "cb-002",
			TransactionID:   "txn-002",
			Amount:          250.50,
			Currency:        "USD",
			ReasonCode:      "4853",
			ReasonCategory:  models.CategoryConsumerDispute,
			FilingDate:      time.Now().Add(-24 * time.Hour),
			DisputeDeadline: time.Now().Add(96 * time.Hour),
			ProcessorID:     "processor_a",
			OriginCity:      "New York",
			DestinationCity: "London",
			BookingDate:     time.Now().Add(-72 * time.Hour),
			CustomerID:      "cust-001",
			Status:          models.StatusWon,
			CardNetwork:     "mastercard",
		},
		{
			ID:              "cb-003",
			TransactionID:   "txn-003",
			Amount:          500.00,
			Currency:        "EUR",
			ReasonCode:      "4831",
			ReasonCategory:  models.CategoryProcessingError,
			FilingDate:      time.Now().Add(-12 * time.Hour),
			DisputeDeadline: time.Now().Add(120 * time.Hour),
			ProcessorID:     "processor_b",
			OriginCity:      "Paris",
			DestinationCity: "Tokyo",
			BookingDate:     time.Now().Add(-48 * time.Hour),
			CustomerID:      "cust-002",
			Status:          models.StatusLost,
			CardNetwork:     "visa",
		},
	}

	for _, cb := range chargebacks {
		s.Insert(cb)
	}

	ing := ingestion.NewService(s)
	eng := alerts.NewEngine()
	pred := &prediction.HeuristicPredictor{}

	srv := NewServer(s, ing, eng, pred, nil, nil)
	return srv, s
}

func TestHealthEndpoint(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if body["status"] != "ok" {
		t.Errorf("expected status ok, got %v", body["status"])
	}
	if body["chargebacks"].(float64) != 3 {
		t.Errorf("expected 3 chargebacks, got %v", body["chargebacks"])
	}
}

func TestIngestProcessorA(t *testing.T) {
	srv, _ := testServer(t)

	payload := `[{
		"dispute_id": "cb-100",
		"amount_cents": 9999,
		"currency": "USD",
		"reason": {"code": "4837", "description": "Fraud"},
		"transaction": {"id": "txn-100", "booking_date": "2025-06-01"},
		"booking": {"origin": "Miami", "destination": "Cancun"},
		"customer_id": "cust-100",
		"filing_date": "2025-07-01",
		"dispute_deadline": "2025-08-01",
		"status": "open",
		"card_network": "visa"
	}]`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/processor_a", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env Envelope[ingestion.IngestResult]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if env.Data.Inserted != 1 {
		t.Errorf("expected 1 inserted, got %d", env.Data.Inserted)
	}
	if env.Data.Format != "processor_a" {
		t.Errorf("expected format processor_a, got %s", env.Data.Format)
	}
}

func TestIngestUnknownFormat(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/ingest/unknown_format", bytes.NewBufferString("{}"))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}
}

func TestListChargebacks(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chargebacks", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]models.Chargeback]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) != 3 {
		t.Errorf("expected 3 chargebacks, got %d", len(env.Data))
	}
	if env.Meta == nil {
		t.Fatal("expected meta to be present")
	}
	if env.Meta.Total != 3 {
		t.Errorf("expected total 3, got %d", env.Meta.Total)
	}
}

func TestListChargebacksWithFilter(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chargebacks?currency=EUR", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]models.Chargeback]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) != 1 {
		t.Errorf("expected 1 EUR chargeback, got %d", len(env.Data))
	}
	if env.FiltersApplied["currency"] != "EUR" {
		t.Errorf("expected currency filter in response, got %v", env.FiltersApplied)
	}
}

func TestGetChargebackByID(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chargebacks/cb-001", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[models.Chargeback]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if env.Data.ID != "cb-001" {
		t.Errorf("expected cb-001, got %s", env.Data.ID)
	}
}

func TestGetChargebackNotFound(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chargebacks/nonexistent", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rr.Code)
	}
}

func TestAnalyticsReasonCodes(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/reason-codes", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]store.ReasonCodeAgg]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) == 0 {
		t.Error("expected at least one reason code aggregation")
	}
}

func TestAnalyticsTrends(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/trends", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]store.TrendPoint]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) == 0 {
		t.Error("expected at least one trend point")
	}
}

func TestAnalyticsByProcessor(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/by-processor", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]store.ProcessorAgg]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) == 0 {
		t.Error("expected at least one processor aggregation")
	}
}

func TestAnalyticsRepeatOffenders(t *testing.T) {
	srv, _ := testServer(t)

	// min_disputes=2 so cust-001 (2 disputes) qualifies.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/repeat-offenders?min_disputes=2", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]store.RepeatOffender]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) != 1 {
		t.Errorf("expected 1 repeat offender, got %d", len(env.Data))
	}
}

func TestAnalyticsHighRiskRoutes(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/high-risk-routes", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]store.RouteRisk]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) == 0 {
		t.Error("expected at least one route risk entry")
	}
}

func TestAnalyticsRouteSpikes(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/route-spikes", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[json.RawMessage]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
}

func TestAnalyticsWinRates(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/win-rates", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]store.WinRateAgg]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	// We have 1 won and 1 lost in seed data.
	if len(env.Data) == 0 {
		t.Error("expected at least one win rate entry")
	}
}

func TestAnalyticsStatusSummary(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/analytics/status-summary", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]store.StatusBreakdown]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if len(env.Data) == 0 {
		t.Error("expected at least one status breakdown entry")
	}
}

func TestDashboard(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[map[string]any]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if env.Data["total_chargebacks"].(float64) != 3 {
		t.Errorf("expected 3 total chargebacks, got %v", env.Data["total_chargebacks"])
	}
	if env.Data["total_transactions"].(float64) != 1000 {
		t.Errorf("expected 1000 total transactions, got %v", env.Data["total_transactions"])
	}
}

func TestEvaluateAlerts(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/alerts/evaluate", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]models.Alert]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	// With default engine (no rules), expect empty alert list.
	if env.Data == nil {
		// null is acceptable for empty slice.
	}
}

func TestListAlerts(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var env Envelope[[]models.Alert]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
}

func TestPredictWinRate(t *testing.T) {
	srv, _ := testServer(t)

	cb := models.Chargeback{
		ID:             "cb-predict",
		TransactionID:  "txn-predict",
		Amount:         200.00,
		Currency:       "USD",
		ReasonCode:     "4837",
		ReasonCategory: models.CategoryFraud,
		ProcessorID:    "processor_a",
		CustomerID:     "cust-001",
		Status:         models.StatusOpen,
	}

	body, _ := json.Marshal(cb)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/predict/win-rate", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env Envelope[models.WinRatePrediction]
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if env.Data.EstimatedWinRate <= 0 || env.Data.EstimatedWinRate >= 1 {
		t.Errorf("expected win rate between 0 and 1, got %f", env.Data.EstimatedWinRate)
	}
	if env.Data.Confidence == "" {
		t.Error("expected confidence to be set")
	}
	if len(env.Data.Factors) == 0 {
		t.Error("expected at least one factor")
	}
}

func TestPredictWinRateInvalidBody(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/predict/win-rate", bytes.NewBufferString("not json"))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}
}

func TestDocsNotConfigured(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404 when docs not configured, got %d", rr.Code)
	}
}

func TestCORSPreflight(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/chargebacks", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("expected CORS Allow-Origin header")
	}
	if rr.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Error("expected CORS Allow-Methods header")
	}
}

func TestContentTypeHeader(t *testing.T) {
	srv, _ := testServer(t)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	ct := rr.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %s", ct)
	}
}
