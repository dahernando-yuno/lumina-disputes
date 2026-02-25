package store

import (
	"testing"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
)

func newTestCB(id, txnID, processor string, amount float64, category models.ReasonCategory, status models.Status) models.Chargeback {
	return models.Chargeback{
		ID:              id,
		TransactionID:   txnID,
		Amount:          amount,
		Currency:        "USD",
		ReasonCode:      "10.4",
		ReasonCategory:  category,
		FilingDate:      time.Date(2025, 10, 15, 0, 0, 0, 0, time.UTC),
		DisputeDeadline: time.Date(2025, 11, 15, 0, 0, 0, 0, time.UTC),
		ProcessorID:     processor,
		OriginCity:      "Bangkok",
		DestinationCity: "Singapore",
		BookingDate:     time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC),
		CustomerID:      "cust-001",
		Status:          status,
	}
}

func TestInsert(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(s *Store)
		cb         models.Chargeback
		wantOK     bool
		wantCount  int
	}{
		{
			name:      "insert new chargeback",
			setup:     func(s *Store) {},
			cb:        newTestCB("cb-1", "txn-1", "processor_a", 100.0, models.CategoryFraud, models.StatusOpen),
			wantOK:    true,
			wantCount: 1,
		},
		{
			name: "duplicate transaction_id rejected",
			setup: func(s *Store) {
				s.Insert(newTestCB("cb-1", "txn-1", "processor_a", 100.0, models.CategoryFraud, models.StatusOpen))
			},
			cb:        newTestCB("cb-2", "txn-1", "processor_a", 200.0, models.CategoryFraud, models.StatusOpen),
			wantOK:    false,
			wantCount: 1,
		},
		{
			name: "different transaction_id accepted",
			setup: func(s *Store) {
				s.Insert(newTestCB("cb-1", "txn-1", "processor_a", 100.0, models.CategoryFraud, models.StatusOpen))
			},
			cb:        newTestCB("cb-2", "txn-2", "processor_b", 200.0, models.CategoryConsumerDispute, models.StatusLost),
			wantOK:    true,
			wantCount: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New()
			tt.setup(s)
			ok, err := s.Insert(tt.cb)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ok != tt.wantOK {
				t.Errorf("Insert() ok = %v, want %v", ok, tt.wantOK)
			}
			if s.Count() != tt.wantCount {
				t.Errorf("Count() = %d, want %d", s.Count(), tt.wantCount)
			}
		})
	}
}

func TestBulkInsert(t *testing.T) {
	s := New()
	cbs := []models.Chargeback{
		newTestCB("cb-1", "txn-1", "processor_a", 100.0, models.CategoryFraud, models.StatusOpen),
		newTestCB("cb-2", "txn-2", "processor_b", 200.0, models.CategoryConsumerDispute, models.StatusLost),
		newTestCB("cb-3", "txn-1", "processor_a", 300.0, models.CategoryFraud, models.StatusOpen), // dup
	}
	inserted, dupes := s.BulkInsert(cbs)
	if inserted != 2 {
		t.Errorf("inserted = %d, want 2", inserted)
	}
	if dupes != 1 {
		t.Errorf("duplicates = %d, want 1", dupes)
	}
}

func TestGetByID(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		wantOK  bool
	}{
		{name: "existing ID", id: "cb-1", wantOK: true},
		{name: "non-existing ID", id: "cb-999", wantOK: false},
	}
	s := New()
	s.Insert(newTestCB("cb-1", "txn-1", "processor_a", 100.0, models.CategoryFraud, models.StatusOpen))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cb, ok := s.GetByID(tt.id)
			if ok != tt.wantOK {
				t.Errorf("GetByID(%q) ok = %v, want %v", tt.id, ok, tt.wantOK)
			}
			if ok && cb.ID != tt.id {
				t.Errorf("GetByID(%q) returned ID = %q", tt.id, cb.ID)
			}
		})
	}
}

func TestQuery(t *testing.T) {
	s := New()
	cb1 := newTestCB("cb-1", "txn-1", "processor_a", 100.0, models.CategoryFraud, models.StatusOpen)
	cb1.Currency = "USD"
	cb2 := newTestCB("cb-2", "txn-2", "processor_b", 200.0, models.CategoryConsumerDispute, models.StatusLost)
	cb2.Currency = "SGD"
	cb2.FilingDate = time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	s.Insert(cb1)
	s.Insert(cb2)

	procA := "processor_a"
	catFraud := models.CategoryFraud

	tests := []struct {
		name      string
		filter    QueryFilter
		wantCount int
	}{
		{name: "no filter returns all", filter: QueryFilter{}, wantCount: 2},
		{name: "filter by processor", filter: QueryFilter{ProcessorID: &procA}, wantCount: 1},
		{name: "filter by reason category", filter: QueryFilter{ReasonCategory: &catFraud}, wantCount: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.Query(tt.filter)
			if len(got) != tt.wantCount {
				t.Errorf("Query() returned %d, want %d", len(got), tt.wantCount)
			}
		})
	}
}

func TestTopReasonCodes(t *testing.T) {
	s := New()
	cb1 := newTestCB("cb-1", "txn-1", "processor_a", 100.0, models.CategoryFraud, models.StatusOpen)
	cb1.ReasonCode = "10.4"
	cb2 := newTestCB("cb-2", "txn-2", "processor_a", 200.0, models.CategoryFraud, models.StatusLost)
	cb2.ReasonCode = "10.4"
	cb3 := newTestCB("cb-3", "txn-3", "processor_b", 50.0, models.CategoryConsumerDispute, models.StatusOpen)
	cb3.ReasonCode = "13.1"
	s.Insert(cb1)
	s.Insert(cb2)
	s.Insert(cb3)

	result := s.TopReasonCodes(QueryFilter{}, 10)
	if len(result) != 2 {
		t.Fatalf("expected 2 reason codes, got %d", len(result))
	}
	if result[0].ReasonCode != "10.4" || result[0].Count != 2 {
		t.Errorf("expected top reason code 10.4 with count 2, got %s with %d", result[0].ReasonCode, result[0].Count)
	}
}

func TestRepeatOffenders(t *testing.T) {
	s := New()
	for i := 0; i < 4; i++ {
		cb := newTestCB("cb-"+string(rune('A'+i)), "txn-"+string(rune('A'+i)), "processor_a", 100.0, models.CategoryFraud, models.StatusOpen)
		cb.CustomerID = "repeat-cust"
		s.Insert(cb)
	}
	cb := newTestCB("cb-X", "txn-X", "processor_a", 50.0, models.CategoryFraud, models.StatusOpen)
	cb.CustomerID = "single-cust"
	s.Insert(cb)

	result := s.RepeatOffenders(QueryFilter{}, 3)
	if len(result) != 1 {
		t.Fatalf("expected 1 repeat offender, got %d", len(result))
	}
	if result[0].CustomerID != "repeat-cust" || result[0].DisputeCount != 4 {
		t.Errorf("expected repeat-cust with 4 disputes, got %s with %d", result[0].CustomerID, result[0].DisputeCount)
	}
}

func TestStatusSummary(t *testing.T) {
	s := New()
	s.Insert(newTestCB("cb-1", "txn-1", "p", 100, models.CategoryFraud, models.StatusOpen))
	s.Insert(newTestCB("cb-2", "txn-2", "p", 100, models.CategoryFraud, models.StatusOpen))
	s.Insert(newTestCB("cb-3", "txn-3", "p", 100, models.CategoryFraud, models.StatusLost))

	result := s.StatusSummary(QueryFilter{})
	if len(result) != 2 {
		t.Fatalf("expected 2 statuses, got %d", len(result))
	}
	if result[0].Status != "open" || result[0].Count != 2 {
		t.Errorf("expected open with 2, got %s with %d", result[0].Status, result[0].Count)
	}
}

func TestWinRateByCategory(t *testing.T) {
	s := New()
	s.Insert(newTestCB("cb-1", "txn-1", "p", 100, models.CategoryFraud, models.StatusWon))
	s.Insert(newTestCB("cb-2", "txn-2", "p", 100, models.CategoryFraud, models.StatusLost))
	s.Insert(newTestCB("cb-3", "txn-3", "p", 100, models.CategoryFraud, models.StatusWon))
	s.Insert(newTestCB("cb-4", "txn-4", "p", 100, models.CategoryFraud, models.StatusOpen)) // ignored

	result := s.WinRateByCategory(QueryFilter{})
	if len(result) != 1 {
		t.Fatalf("expected 1 category, got %d", len(result))
	}
	if result[0].Total != 3 || result[0].Won != 2 {
		t.Errorf("expected 3 total, 2 won; got %d total, %d won", result[0].Total, result[0].Won)
	}
	expectedRate := 66.67
	if result[0].WinRate != expectedRate {
		t.Errorf("expected win rate %.2f, got %.2f", expectedRate, result[0].WinRate)
	}
}
