package alerts

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// helper: build a minimal chargeback with sensible defaults.
func makeCB(id, customerID, origin, dest string, amount float64, filingDate time.Time, status models.Status) models.Chargeback {
	return models.Chargeback{
		ID:              id,
		TransactionID:   "txn-" + id,
		Amount:          amount,
		Currency:        "USD",
		ReasonCode:      "RC01",
		ReasonCategory:  models.CategoryConsumerDispute,
		FilingDate:      filingDate,
		DisputeDeadline: filingDate.Add(30 * 24 * time.Hour),
		ProcessorID:     "proc-1",
		OriginCity:      origin,
		DestinationCity: dest,
		BookingDate:     filingDate.Add(-7 * 24 * time.Hour),
		CustomerID:      customerID,
		Status:          status,
	}
}

// ---------------------------------------------------------------------------
// RateThresholdRule
// ---------------------------------------------------------------------------

func TestRateThresholdRule(t *testing.T) {
	tests := []struct {
		name        string
		cbCount     int
		totalTxn    int
		threshold   float64
		wantFired   bool
	}{
		{
			name:      "rate exceeds threshold (2% > 1.5%)",
			cbCount:   20,
			totalTxn:  1000,
			threshold: 0.015,
			wantFired: true,
		},
		{
			name:      "rate below threshold (0.1% < 1.5%)",
			cbCount:   10,
			totalTxn:  10000,
			threshold: 0.015,
			wantFired: false,
		},
		{
			name:      "zero total transactions",
			cbCount:   5,
			totalTxn:  0,
			threshold: 0.015,
			wantFired: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := store.New()
			s.SetTotalTransactions(tt.totalTxn)
			now := time.Now()
			for i := 0; i < tt.cbCount; i++ {
				id := fmt.Sprintf("cb-%d", i)
				s.Insert(makeCB(id, "cust-1", "NYC", "LAX", 100.0, now, models.StatusOpen))
			}

			rule := &RateThresholdRule{Threshold: tt.threshold}
			alerts := rule.Evaluate(s)

			if tt.wantFired && len(alerts) == 0 {
				t.Fatal("expected alert to fire but got none")
			}
			if !tt.wantFired && len(alerts) > 0 {
				t.Fatalf("expected no alerts but got %d", len(alerts))
			}
			if tt.wantFired {
				a := alerts[0]
				if a.Severity != "critical" {
					t.Errorf("severity = %q, want critical", a.Severity)
				}
				if a.Type != "rate_threshold" {
					t.Errorf("type = %q, want rate_threshold", a.Type)
				}
				if !strings.Contains(a.Message, "exceeds threshold") {
					t.Errorf("message %q missing 'exceeds threshold'", a.Message)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// RepeatOffenderRule
// ---------------------------------------------------------------------------

func TestRepeatOffenderRule(t *testing.T) {
	tests := []struct {
		name        string
		customers   map[string]int // customerID -> dispute count
		minDisputes int
		wantCount   int
	}{
		{
			name:        "customer with 4 disputes fires alert",
			customers:   map[string]int{"cust-A": 4, "cust-B": 1},
			minDisputes: 3,
			wantCount:   1,
		},
		{
			name:        "all customers have 1 dispute — no alert",
			customers:   map[string]int{"cust-A": 1, "cust-B": 1, "cust-C": 1},
			minDisputes: 3,
			wantCount:   0,
		},
		{
			name:        "multiple offenders",
			customers:   map[string]int{"cust-A": 5, "cust-B": 3, "cust-C": 2},
			minDisputes: 3,
			wantCount:   2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := store.New()
			now := time.Now()
			seq := 0
			for custID, count := range tt.customers {
				for i := 0; i < count; i++ {
					id := fmt.Sprintf("cb-%d", seq)
					seq++
					s.Insert(makeCB(id, custID, "NYC", "LAX", 250.0, now, models.StatusOpen))
				}
			}

			rule := &RepeatOffenderRule{MinDisputes: tt.minDisputes}
			alerts := rule.Evaluate(s)

			if len(alerts) != tt.wantCount {
				t.Fatalf("got %d alerts, want %d", len(alerts), tt.wantCount)
			}
			for _, a := range alerts {
				if a.Severity != "high" {
					t.Errorf("severity = %q, want high", a.Severity)
				}
				if a.Type != "repeat_offender" {
					t.Errorf("type = %q, want repeat_offender", a.Type)
				}
				if !strings.Contains(a.Message, "disputes totaling") {
					t.Errorf("message %q missing expected content", a.Message)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// RouteSpikeRule
// ---------------------------------------------------------------------------

func TestRouteSpikeRule(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(s *store.Store)
		threshold float64
		wantFired bool
	}{
		{
			name: "spike detected — many recent, few prior",
			setup: func(s *store.Store) {
				now := time.Now()
				// Prior period: 31-60 days ago — 2 chargebacks
				for i := 0; i < 2; i++ {
					id := fmt.Sprintf("prior-%d", i)
					cb := makeCB(id, "cust-1", "JFK", "LHR", 500.0, now.AddDate(0, 0, -45), models.StatusOpen)
					s.Insert(cb)
				}
				// Recent period: last 30 days — 10 chargebacks
				for i := 0; i < 10; i++ {
					id := fmt.Sprintf("recent-%d", i)
					cb := makeCB(id, "cust-1", "JFK", "LHR", 500.0, now.AddDate(0, 0, -5), models.StatusOpen)
					s.Insert(cb)
				}
			},
			threshold: 100.0,
			wantFired: true,
		},
		{
			name: "even distribution — no spike",
			setup: func(s *store.Store) {
				now := time.Now()
				// Prior period: 5 chargebacks
				for i := 0; i < 5; i++ {
					id := fmt.Sprintf("prior-%d", i)
					cb := makeCB(id, "cust-1", "JFK", "LHR", 500.0, now.AddDate(0, 0, -45), models.StatusOpen)
					s.Insert(cb)
				}
				// Recent period: 5 chargebacks (same count)
				for i := 0; i < 5; i++ {
					id := fmt.Sprintf("recent-%d", i)
					cb := makeCB(id, "cust-1", "JFK", "LHR", 500.0, now.AddDate(0, 0, -5), models.StatusOpen)
					s.Insert(cb)
				}
			},
			threshold: 100.0,
			wantFired: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := store.New()
			tt.setup(s)

			rule := &RouteSpikeRule{Threshold: tt.threshold}
			alerts := rule.Evaluate(s)

			if tt.wantFired && len(alerts) == 0 {
				t.Fatal("expected alert to fire but got none")
			}
			if !tt.wantFired && len(alerts) > 0 {
				t.Fatalf("expected no alerts but got %d", len(alerts))
			}
			if tt.wantFired {
				a := alerts[0]
				if a.Severity != "high" {
					t.Errorf("severity = %q, want high", a.Severity)
				}
				if a.Type != "route_spike" {
					t.Errorf("type = %q, want route_spike", a.Type)
				}
				if !strings.Contains(a.Message, "spiked") {
					t.Errorf("message %q missing 'spiked'", a.Message)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// DeadlineApproachingRule
// ---------------------------------------------------------------------------

func TestDeadlineApproachingRule(t *testing.T) {
	tests := []struct {
		name           string
		deadlineOffset time.Duration // from now
		status         models.Status
		wantFired      bool
	}{
		{
			name:           "deadline in 24h, status open — fires",
			deadlineOffset: 24 * time.Hour,
			status:         models.StatusOpen,
			wantFired:      true,
		},
		{
			name:           "deadline in 72h, status open — does not fire",
			deadlineOffset: 72 * time.Hour,
			status:         models.StatusOpen,
			wantFired:      false,
		},
		{
			name:           "deadline in 24h, status won — does not fire",
			deadlineOffset: 24 * time.Hour,
			status:         models.StatusWon,
			wantFired:      false,
		},
		{
			name:           "deadline already passed — does not fire",
			deadlineOffset: -2 * time.Hour,
			status:         models.StatusOpen,
			wantFired:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := store.New()
			now := time.Now()
			cb := models.Chargeback{
				ID:              "disp-1",
				TransactionID:   "txn-disp-1",
				Amount:          300.0,
				Currency:        "USD",
				ReasonCode:      "RC01",
				ReasonCategory:  models.CategoryFraud,
				FilingDate:      now.Add(-7 * 24 * time.Hour),
				DisputeDeadline: now.Add(tt.deadlineOffset),
				ProcessorID:     "proc-1",
				OriginCity:      "SFO",
				DestinationCity: "NRT",
				BookingDate:     now.Add(-14 * 24 * time.Hour),
				CustomerID:      "cust-deadline",
				Status:          tt.status,
			}
			s.Insert(cb)

			rule := &DeadlineApproachingRule{HoursThreshold: 48}
			alerts := rule.Evaluate(s)

			if tt.wantFired && len(alerts) == 0 {
				t.Fatal("expected alert to fire but got none")
			}
			if !tt.wantFired && len(alerts) > 0 {
				t.Fatalf("expected no alerts but got %d", len(alerts))
			}
			if tt.wantFired {
				a := alerts[0]
				if a.Severity != "critical" {
					t.Errorf("severity = %q, want critical", a.Severity)
				}
				if a.Type != "deadline_approaching" {
					t.Errorf("type = %q, want deadline_approaching", a.Type)
				}
				if !strings.Contains(a.Message, "deadline in") {
					t.Errorf("message %q missing 'deadline in'", a.Message)
				}
				if !strings.Contains(a.Message, "response required") {
					t.Errorf("message %q missing 'response required'", a.Message)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// NewEngineWithDefaults
// ---------------------------------------------------------------------------

func TestNewEngineWithDefaults(t *testing.T) {
	e := NewEngineWithDefaults()
	if e == nil {
		t.Fatal("NewEngineWithDefaults returned nil")
	}
	if len(e.rules) != 4 {
		t.Fatalf("expected 4 rules, got %d", len(e.rules))
	}

	// Verify the concrete types are registered in the expected order.
	if _, ok := e.rules[0].(*RateThresholdRule); !ok {
		t.Errorf("rules[0] type = %T, want *RateThresholdRule", e.rules[0])
	}
	if _, ok := e.rules[1].(*RepeatOffenderRule); !ok {
		t.Errorf("rules[1] type = %T, want *RepeatOffenderRule", e.rules[1])
	}
	if _, ok := e.rules[2].(*RouteSpikeRule); !ok {
		t.Errorf("rules[2] type = %T, want *RouteSpikeRule", e.rules[2])
	}
	if _, ok := e.rules[3].(*DeadlineApproachingRule); !ok {
		t.Errorf("rules[3] type = %T, want *DeadlineApproachingRule", e.rules[3])
	}
}

// ---------------------------------------------------------------------------
// EvaluateAll integration test
// ---------------------------------------------------------------------------

func TestEvaluateAll(t *testing.T) {
	s := store.New()
	s.SetTotalTransactions(500)
	now := time.Now()

	// Insert 20 chargebacks to trigger rate threshold (20/500 = 4%).
	for i := 0; i < 20; i++ {
		custID := fmt.Sprintf("cust-%d", i%5) // 4 disputes each for cust-0..cust-3
		id := fmt.Sprintf("cb-%d", i)
		cb := makeCB(id, custID, "NYC", "LAX", 100.0, now, models.StatusOpen)
		// Give one an approaching deadline.
		if i == 0 {
			cb.DisputeDeadline = now.Add(12 * time.Hour)
		}
		s.Insert(cb)
	}

	e := NewEngineWithDefaults()
	alerts := e.EvaluateAll(s)

	if len(alerts) == 0 {
		t.Fatal("EvaluateAll should have triggered at least one alert")
	}

	// We expect: 1 rate_threshold + repeat_offenders + 1 deadline_approaching.
	typeCount := make(map[string]int)
	for _, a := range alerts {
		typeCount[a.Type]++
	}

	if typeCount["rate_threshold"] != 1 {
		t.Errorf("rate_threshold alerts = %d, want 1", typeCount["rate_threshold"])
	}
	if typeCount["repeat_offender"] == 0 {
		t.Error("expected at least one repeat_offender alert")
	}
	if typeCount["deadline_approaching"] != 1 {
		t.Errorf("deadline_approaching alerts = %d, want 1", typeCount["deadline_approaching"])
	}

	// Verify alerts were also stored in the engine.
	stored := e.Alerts()
	if len(stored) != len(alerts) {
		t.Errorf("engine stored %d alerts, but EvaluateAll returned %d", len(stored), len(alerts))
	}
}
