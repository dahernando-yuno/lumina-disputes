package ingestion

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
)

// StripeGatewayParser parses JSON webhook payloads from Processor A (stripe_gateway).
type StripeGatewayParser struct{}

func (p *StripeGatewayParser) Format() string { return "processor_a" }

type stripeWebhook struct {
	DisputeID   string  `json:"dispute_id"`
	AmountCents int     `json:"amount_cents"`
	Currency    string  `json:"currency"`
	Reason      struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	} `json:"reason"`
	Transaction struct {
		ID          string `json:"id"`
		BookingDate string `json:"booking_date"`
	} `json:"transaction"`
	Booking struct {
		Origin      string `json:"origin"`
		Destination string `json:"destination"`
	} `json:"booking"`
	CustomerID      string `json:"customer_id"`
	FilingDate      string `json:"filing_date"`
	DisputeDeadline string `json:"dispute_deadline"`
	Status          string `json:"status"`
	CardNetwork     string `json:"card_network"`
}

func (p *StripeGatewayParser) Parse(data []byte) (ParseResult, error) {
	var webhooks []stripeWebhook
	// Try array first, then single object
	if err := json.Unmarshal(data, &webhooks); err != nil {
		var single stripeWebhook
		if err2 := json.Unmarshal(data, &single); err2 != nil {
			return ParseResult{}, fmt.Errorf("invalid JSON: %w", err2)
		}
		webhooks = []stripeWebhook{single}
	}

	var result ParseResult
	for i, w := range webhooks {
		if w.DisputeID == "" || w.Transaction.ID == "" {
			result.Errors = append(result.Errors, ParseError{Record: i, Reason: "missing dispute_id or transaction.id"})
			continue
		}

		filingDate, err := time.Parse(time.RFC3339, w.FilingDate)
		if err != nil {
			filingDate, err = time.Parse("2006-01-02", w.FilingDate)
			if err != nil {
				result.Errors = append(result.Errors, ParseError{Record: i, Reason: "invalid filing_date"})
				continue
			}
		}

		deadline, _ := time.Parse(time.RFC3339, w.DisputeDeadline)
		if deadline.IsZero() {
			deadline, _ = time.Parse("2006-01-02", w.DisputeDeadline)
		}

		bookingDate, _ := time.Parse("2006-01-02", w.Transaction.BookingDate)

		result.Chargebacks = append(result.Chargebacks, models.Chargeback{
			ID:              w.DisputeID,
			TransactionID:   w.Transaction.ID,
			Amount:          float64(w.AmountCents) / 100.0,
			Currency:        w.Currency,
			ReasonCode:      w.Reason.Code,
			ReasonCategory:  MapReasonCategory(w.Reason.Code),
			FilingDate:      filingDate,
			DisputeDeadline: deadline,
			ProcessorID:     "processor_a",
			OriginCity:      w.Booking.Origin,
			DestinationCity: w.Booking.Destination,
			BookingDate:     bookingDate,
			CustomerID:      w.CustomerID,
			Status:          mapStatus(w.Status),
			CardNetwork:     w.CardNetwork,
			Description:     w.Reason.Description,
		})
	}
	return result, nil
}

func mapStatus(s string) models.Status {
	switch s {
	case "won":
		return models.StatusWon
	case "lost":
		return models.StatusLost
	case "under_review":
		return models.StatusUnderReview
	default:
		return models.StatusOpen
	}
}
