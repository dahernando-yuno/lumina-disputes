package ingestion

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
)

// TravelSecureParser parses email text reports from Processor C (travel_secure).
type TravelSecureParser struct{}

func (p *TravelSecureParser) Format() string { return "processor_c" }

var blockSep = regexp.MustCompile(`(?m)^---+$`)

var patterns = map[string]*regexp.Regexp{
	"dispute_id":       regexp.MustCompile(`(?i)Dispute\s*ID:\s*(\S+)`),
	"transaction_id":   regexp.MustCompile(`(?i)Transaction\s*ID:\s*(\S+)`),
	"amount":           regexp.MustCompile(`(?i)Amount:\s*([A-Z]{3})\s+([\d,]+\.?\d*)`),
	"reason_code":      regexp.MustCompile(`(?i)Reason\s*Code:\s*(\S+)`),
	"filing_date":      regexp.MustCompile(`(?i)Filing\s*Date:\s*(\d{2}-[A-Za-z]{3}-\d{4})`),
	"dispute_deadline": regexp.MustCompile(`(?i)Deadline:\s*(\d{2}-[A-Za-z]{3}-\d{4})`),
	"route":            regexp.MustCompile(`(?i)Route:\s*(.+?)\s+to\s+(.+?)(?:\s*$)`),
	"customer_id":      regexp.MustCompile(`(?i)Customer\s*ID:\s*(\S+)`),
	"booking_date":     regexp.MustCompile(`(?i)Booking\s*Date:\s*(\d{2}-[A-Za-z]{3}-\d{4})`),
	"status":           regexp.MustCompile(`(?i)Status:\s*(\S+)`),
	"card_network":     regexp.MustCompile(`(?i)Card\s*Network:\s*(\S+)`),
}

func (p *TravelSecureParser) Parse(data []byte) (ParseResult, error) {
	text := string(data)
	blocks := blockSep.Split(text, -1)
	if len(blocks) == 1 {
		blocks = []string{text}
	}

	var result ParseResult
	for i, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}

		extract := func(name string) string {
			m := patterns[name].FindStringSubmatch(block)
			if len(m) < 2 {
				return ""
			}
			return strings.TrimSpace(m[1])
		}

		disputeID := extract("dispute_id")
		txnID := extract("transaction_id")
		if disputeID == "" || txnID == "" {
			result.Errors = append(result.Errors, ParseError{Record: i, Reason: "missing Dispute ID or Transaction ID"})
			continue
		}

		amtMatch := patterns["amount"].FindStringSubmatch(block)
		if len(amtMatch) < 3 {
			result.Errors = append(result.Errors, ParseError{Record: i, Reason: "missing amount"})
			continue
		}
		currency := amtMatch[1]
		amountStr := strings.ReplaceAll(amtMatch[2], ",", "")
		amount, err := strconv.ParseFloat(amountStr, 64)
		if err != nil {
			result.Errors = append(result.Errors, ParseError{Record: i, Reason: fmt.Sprintf("invalid amount: %s", amountStr)})
			continue
		}

		filingDate, err := time.Parse("02-Jan-2006", extract("filing_date"))
		if err != nil {
			result.Errors = append(result.Errors, ParseError{Record: i, Reason: "invalid filing date"})
			continue
		}

		deadline, _ := time.Parse("02-Jan-2006", extract("dispute_deadline"))
		bookingDate, _ := time.Parse("02-Jan-2006", extract("booking_date"))

		var origin, dest string
		routeMatch := patterns["route"].FindStringSubmatch(block)
		if len(routeMatch) >= 3 {
			origin = strings.TrimSpace(routeMatch[1])
			dest = strings.TrimSpace(routeMatch[2])
		}

		reasonCode := extract("reason_code")
		result.Chargebacks = append(result.Chargebacks, models.Chargeback{
			ID:              disputeID,
			TransactionID:   txnID,
			Amount:          amount,
			Currency:        currency,
			ReasonCode:      reasonCode,
			ReasonCategory:  MapReasonCategory(reasonCode),
			FilingDate:      filingDate,
			DisputeDeadline: deadline,
			ProcessorID:     "processor_c",
			OriginCity:      origin,
			DestinationCity: dest,
			BookingDate:     bookingDate,
			CustomerID:      extract("customer_id"),
			Status:          mapStatus(strings.ToLower(extract("status"))),
			CardNetwork:     extract("card_network"),
		})
	}
	return result, nil
}
