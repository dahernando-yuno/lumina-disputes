package ingestion

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
)

// AsiaPayParser parses CSV batch files from Processor B (asia_pay).
type AsiaPayParser struct{}

func (p *AsiaPayParser) Format() string { return "processor_b" }

func (p *AsiaPayParser) Parse(data []byte) (ParseResult, error) {
	r := csv.NewReader(strings.NewReader(string(data)))

	header, err := r.Read()
	if err != nil {
		return ParseResult{}, fmt.Errorf("failed to read CSV header: %w", err)
	}

	colIdx := make(map[string]int)
	for i, h := range header {
		colIdx[strings.TrimSpace(strings.ToLower(h))] = i
	}

	requiredCols := []string{"dispute_id", "transaction_id", "amount", "currency", "reason_code", "filing_date"}
	for _, c := range requiredCols {
		if _, ok := colIdx[c]; !ok {
			return ParseResult{}, fmt.Errorf("missing required column: %s", c)
		}
	}

	var result ParseResult
	row := 0
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			result.Errors = append(result.Errors, ParseError{Record: row, Reason: err.Error()})
			row++
			continue
		}
		row++

		getCol := func(name string) string {
			if idx, ok := colIdx[name]; ok && idx < len(record) {
				return strings.TrimSpace(record[idx])
			}
			return ""
		}

		disputeID := getCol("dispute_id")
		txnID := getCol("transaction_id")
		if disputeID == "" || txnID == "" {
			result.Errors = append(result.Errors, ParseError{Record: row, Reason: "missing dispute_id or transaction_id"})
			continue
		}

		amount, err := strconv.ParseFloat(getCol("amount"), 64)
		if err != nil {
			result.Errors = append(result.Errors, ParseError{Record: row, Reason: "invalid amount"})
			continue
		}

		filingDate, err := time.Parse("2006-01-02", getCol("filing_date"))
		if err != nil {
			result.Errors = append(result.Errors, ParseError{Record: row, Reason: "invalid filing_date"})
			continue
		}

		deadline, _ := time.Parse("2006-01-02", getCol("dispute_deadline"))
		bookingDate, _ := time.Parse("2006-01-02", getCol("booking_date"))
		reasonCode := getCol("reason_code")

		result.Chargebacks = append(result.Chargebacks, models.Chargeback{
			ID:              disputeID,
			TransactionID:   txnID,
			Amount:          amount,
			Currency:        getCol("currency"),
			ReasonCode:      reasonCode,
			ReasonCategory:  MapReasonCategory(reasonCode),
			FilingDate:      filingDate,
			DisputeDeadline: deadline,
			ProcessorID:     "processor_b",
			OriginCity:      getCol("origin_city"),
			DestinationCity: getCol("destination_city"),
			BookingDate:     bookingDate,
			CustomerID:      getCol("customer_id"),
			Status:          mapStatus(getCol("status")),
			CardNetwork:     getCol("card_network"),
		})
	}
	return result, nil
}
