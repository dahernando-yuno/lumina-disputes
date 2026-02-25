package ingestion

import (
	"testing"

	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// ---------------------------------------------------------------------------
// Processor A  StripeGateway
// ---------------------------------------------------------------------------

func TestStripeGatewayParser(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCount  int
		wantErrors int
		wantErr    bool
	}{
		{
			name: "valid single webhook",
			input: `{
				"dispute_id":"cb-t1",
				"amount_cents":15000,
				"currency":"USD",
				"reason":{"code":"4837","description":"Fraud"},
				"transaction":{"id":"txn-t1","booking_date":"2025-06-01"},
				"booking":{"origin":"Bangkok","destination":"Singapore"},
				"customer_id":"cust-t1",
				"filing_date":"2025-07-01",
				"dispute_deadline":"2025-08-01",
				"status":"open",
				"card_network":"visa"
			}`,
			wantCount:  1,
			wantErrors: 0,
			wantErr:    false,
		},
		{
			name: "valid array of webhooks",
			input: `[
				{
					"dispute_id":"cb-t1","amount_cents":15000,"currency":"USD",
					"reason":{"code":"4837","description":"Fraud"},
					"transaction":{"id":"txn-t1","booking_date":"2025-06-01"},
					"booking":{"origin":"Bangkok","destination":"Singapore"},
					"customer_id":"cust-t1","filing_date":"2025-07-01",
					"dispute_deadline":"2025-08-01","status":"open","card_network":"visa"
				},
				{
					"dispute_id":"cb-t2","amount_cents":20000,"currency":"EUR",
					"reason":{"code":"4853","description":"Consumer dispute"},
					"transaction":{"id":"txn-t2","booking_date":"2025-06-15"},
					"booking":{"origin":"Tokyo","destination":"Seoul"},
					"customer_id":"cust-t2","filing_date":"2025-07-10",
					"dispute_deadline":"2025-08-10","status":"under_review","card_network":"mastercard"
				}
			]`,
			wantCount:  2,
			wantErrors: 0,
			wantErr:    false,
		},
		{
			name: "missing dispute_id",
			input: `{
				"amount_cents":15000,"currency":"USD",
				"reason":{"code":"4837","description":"Fraud"},
				"transaction":{"id":"txn-t1","booking_date":"2025-06-01"},
				"booking":{"origin":"Bangkok","destination":"Singapore"},
				"customer_id":"cust-t1","filing_date":"2025-07-01",
				"dispute_deadline":"2025-08-01","status":"open","card_network":"visa"
			}`,
			wantCount:  0,
			wantErrors: 1,
			wantErr:    false,
		},
		{
			name:       "invalid JSON",
			input:      "not json",
			wantCount:  0,
			wantErrors: 0,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &StripeGatewayParser{}
			result, err := p.Parse([]byte(tt.input))

			if (err != nil) != tt.wantErr {
				t.Fatalf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got := len(result.Chargebacks); got != tt.wantCount {
				t.Errorf("len(Chargebacks) = %d, want %d", got, tt.wantCount)
			}
			if got := len(result.Errors); got != tt.wantErrors {
				t.Errorf("len(Errors) = %d, want %d", got, tt.wantErrors)
			}

			// Verify amount conversion for the valid single webhook case.
			if tt.name == "valid single webhook" && len(result.Chargebacks) == 1 {
				cb := result.Chargebacks[0]
				if cb.Amount != 150.00 {
					t.Errorf("Amount = %v, want 150.00 (amount_cents/100)", cb.Amount)
				}
				if cb.ProcessorID != "processor_a" {
					t.Errorf("ProcessorID = %q, want %q", cb.ProcessorID, "processor_a")
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Processor B  AsiaPay
// ---------------------------------------------------------------------------

func TestAsiaPayParser(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCount  int
		wantErrors int
		wantErr    bool
	}{
		{
			name: "valid CSV with 2 rows",
			input: "dispute_id,transaction_id,amount,currency,reason_code,filing_date,dispute_deadline,origin_city,destination_city,booking_date,customer_id,status,card_network\n" +
				"cb-t1,txn-t1,150.00,USD,4837,2025-07-01,2025-08-01,Bangkok,Singapore,2025-06-01,cust-t1,open,visa\n" +
				"cb-t2,txn-t2,200.00,EUR,4853,2025-07-10,2025-08-10,Tokyo,Seoul,2025-06-15,cust-t2,won,mastercard\n",
			wantCount:  2,
			wantErrors: 0,
			wantErr:    false,
		},
		{
			name:       "missing header column",
			input:      "dispute_id,transaction_id,currency,reason_code,filing_date\ncb-t1,txn-t1,USD,4837,2025-07-01\n",
			wantCount:  0,
			wantErrors: 0,
			wantErr:    true,
		},
		{
			name: "invalid amount",
			input: "dispute_id,transaction_id,amount,currency,reason_code,filing_date\n" +
				"cb-t1,txn-t1,not-a-number,USD,4837,2025-07-01\n",
			wantCount:  0,
			wantErrors: 1,
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &AsiaPayParser{}
			result, err := p.Parse([]byte(tt.input))

			if (err != nil) != tt.wantErr {
				t.Fatalf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got := len(result.Chargebacks); got != tt.wantCount {
				t.Errorf("len(Chargebacks) = %d, want %d", got, tt.wantCount)
			}
			if got := len(result.Errors); got != tt.wantErrors {
				t.Errorf("len(Errors) = %d, want %d", got, tt.wantErrors)
			}

			// Verify parsed values for the valid case.
			if tt.name == "valid CSV with 2 rows" && len(result.Chargebacks) == 2 {
				cb := result.Chargebacks[0]
				if cb.Amount != 150.00 {
					t.Errorf("Amount = %v, want 150.00", cb.Amount)
				}
				if cb.ProcessorID != "processor_b" {
					t.Errorf("ProcessorID = %q, want %q", cb.ProcessorID, "processor_b")
				}
				if cb.OriginCity != "Bangkok" {
					t.Errorf("OriginCity = %q, want %q", cb.OriginCity, "Bangkok")
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Processor C  TravelSecure
// ---------------------------------------------------------------------------

func TestTravelSecureParser(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCount  int
		wantErrors int
		wantErr    bool
	}{
		{
			name: "valid email block",
			input: "Dispute ID: cb-t1\n" +
				"Transaction ID: txn-t1\n" +
				"Amount: USD 150.00\n" +
				"Reason Code: 4837\n" +
				"Filing Date: 01-Jul-2025\n" +
				"Deadline: 01-Aug-2025\n" +
				"Customer ID: cust-t1\n" +
				"Booking Date: 01-Jun-2025\n" +
				"Status: Open\n" +
				"Card Network: visa\n" +
				"Route: Bangkok to Singapore\n",
			wantCount:  1,
			wantErrors: 0,
			wantErr:    false,
		},
		{
			name: "two blocks separated by ---",
			input: "Dispute ID: cb-t1\n" +
				"Transaction ID: txn-t1\n" +
				"Amount: USD 150.00\n" +
				"Reason Code: 4837\n" +
				"Filing Date: 01-Jul-2025\n" +
				"Customer ID: cust-t1\n" +
				"Route: Bangkok to Singapore\n" +
				"---\n" +
				"Dispute ID: cb-t2\n" +
				"Transaction ID: txn-t2\n" +
				"Amount: EUR 200.00\n" +
				"Reason Code: 4853\n" +
				"Filing Date: 10-Jul-2025\n" +
				"Customer ID: cust-t2\n" +
				"Route: Tokyo to Seoul\n",
			wantCount:  2,
			wantErrors: 0,
			wantErr:    false,
		},
		{
			name: "missing amount",
			input: "Dispute ID: cb-t1\n" +
				"Transaction ID: txn-t1\n" +
				"Reason Code: 4837\n" +
				"Filing Date: 01-Jul-2025\n",
			wantCount:  0,
			wantErrors: 1,
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &TravelSecureParser{}
			result, err := p.Parse([]byte(tt.input))

			if (err != nil) != tt.wantErr {
				t.Fatalf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got := len(result.Chargebacks); got != tt.wantCount {
				t.Errorf("len(Chargebacks) = %d, want %d", got, tt.wantCount)
			}
			if got := len(result.Errors); got != tt.wantErrors {
				t.Errorf("len(Errors) = %d, want %d", got, tt.wantErrors)
			}

			// Verify parsed values for the valid email block case.
			if tt.name == "valid email block" && len(result.Chargebacks) == 1 {
				cb := result.Chargebacks[0]
				if cb.Amount != 150.00 {
					t.Errorf("Amount = %v, want 150.00", cb.Amount)
				}
				if cb.Currency != "USD" {
					t.Errorf("Currency = %q, want %q", cb.Currency, "USD")
				}
				if cb.ProcessorID != "processor_c" {
					t.Errorf("ProcessorID = %q, want %q", cb.ProcessorID, "processor_c")
				}
				if cb.OriginCity != "Bangkok" {
					t.Errorf("OriginCity = %q, want %q", cb.OriginCity, "Bangkok")
				}
				if cb.DestinationCity != "Singapore" {
					t.Errorf("DestinationCity = %q, want %q", cb.DestinationCity, "Singapore")
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Processor D  GlobalPayments
// ---------------------------------------------------------------------------

func TestGlobalPaymentsParser(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCount  int
		wantErrors int
		wantErr    bool
	}{
		{
			name: "valid JSON array",
			input: `[{
				"dispute_id":"cb-t1","transaction_id":"txn-t1",
				"amount":"150.00","currency":"USD","reason_code":"4837",
				"filing_date":"2025-07-01","dispute_deadline":"2025-08-01",
				"route_from":"Bangkok","route_to":"Singapore",
				"booking_date":"2025-06-01","customer_id":"cust-t1",
				"dispute_status":"open","card_network":"visa"
			}]`,
			wantCount:  1,
			wantErrors: 0,
			wantErr:    false,
		},
		{
			name: "wrapper object",
			input: `{"disputes":[{
				"dispute_id":"cb-t1","transaction_id":"txn-t1",
				"amount":"150.00","currency":"USD","reason_code":"4837",
				"filing_date":"2025-07-01","dispute_deadline":"2025-08-01",
				"route_from":"Bangkok","route_to":"Singapore",
				"booking_date":"2025-06-01","customer_id":"cust-t1",
				"dispute_status":"open","card_network":"visa"
			}]}`,
			wantCount:  1,
			wantErrors: 0,
			wantErr:    false,
		},
		{
			name: "invalid amount string",
			input: `[{
				"dispute_id":"cb-t1","transaction_id":"txn-t1",
				"amount":"not-a-number","currency":"USD","reason_code":"4837",
				"filing_date":"2025-07-01","dispute_deadline":"2025-08-01",
				"route_from":"Bangkok","route_to":"Singapore",
				"booking_date":"2025-06-01","customer_id":"cust-t1",
				"dispute_status":"open","card_network":"visa"
			}]`,
			wantCount:  0,
			wantErrors: 1,
			wantErr:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &GlobalPaymentsParser{}
			result, err := p.Parse([]byte(tt.input))

			if (err != nil) != tt.wantErr {
				t.Fatalf("Parse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got := len(result.Chargebacks); got != tt.wantCount {
				t.Errorf("len(Chargebacks) = %d, want %d", got, tt.wantCount)
			}
			if got := len(result.Errors); got != tt.wantErrors {
				t.Errorf("len(Errors) = %d, want %d", got, tt.wantErrors)
			}

			// Verify parsed values for the valid JSON array case.
			if tt.name == "valid JSON array" && len(result.Chargebacks) == 1 {
				cb := result.Chargebacks[0]
				if cb.Amount != 150.00 {
					t.Errorf("Amount = %v, want 150.00", cb.Amount)
				}
				if cb.ProcessorID != "processor_d" {
					t.Errorf("ProcessorID = %q, want %q", cb.ProcessorID, "processor_d")
				}
				if cb.OriginCity != "Bangkok" {
					t.Errorf("OriginCity = %q, want %q", cb.OriginCity, "Bangkok")
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// MapReasonCategory
// ---------------------------------------------------------------------------

func TestMapReasonCategory(t *testing.T) {
	tests := []struct {
		code string
		want models.ReasonCategory
	}{
		{"10.4", models.CategoryFraud},
		{"4837", models.CategoryFraud},
		{"4863", models.CategoryFraud},
		{"11.1", models.CategoryAuthError},
		{"4808", models.CategoryAuthError},
		{"12.1", models.CategoryProcessingError},
		{"4831", models.CategoryProcessingError},
		{"4834", models.CategoryProcessingError},
		{"13.1", models.CategoryConsumerDispute},
		{"4853", models.CategoryConsumerDispute},
		{"4855", models.CategoryConsumerDispute},
		{"9999", models.CategoryConsumerDispute}, // default
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			got := MapReasonCategory(tt.code)
			if got != tt.want {
				t.Errorf("MapReasonCategory(%q) = %q, want %q", tt.code, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Service dedup
// ---------------------------------------------------------------------------

func TestServiceDedup(t *testing.T) {
	s := store.New()
	svc := NewService(s)

	payload := []byte(`[{"dispute_id":"cb-t1","amount_cents":15000,"currency":"USD","reason":{"code":"4837","description":"Fraud"},"transaction":{"id":"txn-t1","booking_date":"2025-06-01"},"booking":{"origin":"Bangkok","destination":"Singapore"},"customer_id":"cust-t1","filing_date":"2025-07-01","dispute_deadline":"2025-08-01","status":"open","card_network":"visa"}]`)

	// First ingestion: should insert 1 record.
	res1, err := svc.Ingest("processor_a", payload)
	if err != nil {
		t.Fatalf("first Ingest() error = %v", err)
	}
	if res1.Inserted != 1 {
		t.Errorf("first Ingest: Inserted = %d, want 1", res1.Inserted)
	}
	if res1.Duplicates != 0 {
		t.Errorf("first Ingest: Duplicates = %d, want 0", res1.Duplicates)
	}

	// Second ingestion of the same payload: should report 0 inserted, 1 duplicate.
	res2, err := svc.Ingest("processor_a", payload)
	if err != nil {
		t.Fatalf("second Ingest() error = %v", err)
	}
	if res2.Inserted != 0 {
		t.Errorf("second Ingest: Inserted = %d, want 0", res2.Inserted)
	}
	if res2.Duplicates != 1 {
		t.Errorf("second Ingest: Duplicates = %d, want 1", res2.Duplicates)
	}

	// Store should contain exactly 1 record.
	if got := s.Count(); got != 1 {
		t.Errorf("store.Count() = %d, want 1", got)
	}
}
