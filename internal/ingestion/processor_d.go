package ingestion

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
)

// GlobalPaymentsParser parses JSON array responses from Processor D (global_payments).
type GlobalPaymentsParser struct{}

func (p *GlobalPaymentsParser) Format() string { return "processor_d" }

type globalPaymentRecord struct {
	DisputeID       string `json:"dispute_id"`
	TransactionID   string `json:"transaction_id"`
	Amount          string `json:"amount"` // string format
	Currency        string `json:"currency"`
	ReasonCode      string `json:"reason_code"`
	FilingDate      string `json:"filing_date"`
	DisputeDeadline string `json:"dispute_deadline"`
	RouteFrom       string `json:"route_from"`
	RouteTo         string `json:"route_to"`
	BookingDate     string `json:"booking_date"`
	CustomerID      string `json:"customer_id"`
	DisputeStatus   string `json:"dispute_status"`
	CardNetwork     string `json:"card_network"`
	Description     string `json:"description"`
}

func (p *GlobalPaymentsParser) Parse(data []byte) (ParseResult, error) {
	var records []globalPaymentRecord
	if err := json.Unmarshal(data, &records); err != nil {
		// Try wrapper object
		var wrapper struct {
			Disputes []globalPaymentRecord `json:"disputes"`
		}
		if err2 := json.Unmarshal(data, &wrapper); err2 != nil {
			return ParseResult{}, fmt.Errorf("invalid JSON: %w", err2)
		}
		records = wrapper.Disputes
	}

	var result ParseResult
	for i, rec := range records {
		if rec.DisputeID == "" || rec.TransactionID == "" {
			result.Errors = append(result.Errors, ParseError{Record: i, Reason: "missing dispute_id or transaction_id"})
			continue
		}

		amount, err := strconv.ParseFloat(rec.Amount, 64)
		if err != nil {
			result.Errors = append(result.Errors, ParseError{Record: i, Reason: "invalid amount"})
			continue
		}

		filingDate, err := time.Parse("2006-01-02", rec.FilingDate)
		if err != nil {
			filingDate, err = time.Parse(time.RFC3339, rec.FilingDate)
			if err != nil {
				result.Errors = append(result.Errors, ParseError{Record: i, Reason: "invalid filing_date"})
				continue
			}
		}

		deadline, _ := time.Parse("2006-01-02", rec.DisputeDeadline)
		if deadline.IsZero() {
			deadline, _ = time.Parse(time.RFC3339, rec.DisputeDeadline)
		}
		bookingDate, _ := time.Parse("2006-01-02", rec.BookingDate)

		status := mapGlobalStatus(rec.DisputeStatus)

		result.Chargebacks = append(result.Chargebacks, models.Chargeback{
			ID:              rec.DisputeID,
			TransactionID:   rec.TransactionID,
			Amount:          amount,
			Currency:        rec.Currency,
			ReasonCode:      rec.ReasonCode,
			ReasonCategory:  MapReasonCategory(rec.ReasonCode),
			FilingDate:      filingDate,
			DisputeDeadline: deadline,
			ProcessorID:     "processor_d",
			OriginCity:      rec.RouteFrom,
			DestinationCity: rec.RouteTo,
			BookingDate:     bookingDate,
			CustomerID:      rec.CustomerID,
			Status:          status,
			CardNetwork:     rec.CardNetwork,
			Description:     rec.Description,
		})
	}
	return result, nil
}

func mapGlobalStatus(s string) models.Status {
	switch s {
	case "resolved_merchant", "won":
		return models.StatusWon
	case "resolved_cardholder", "lost":
		return models.StatusLost
	case "in_review", "under_review":
		return models.StatusUnderReview
	default:
		return models.StatusOpen
	}
}
