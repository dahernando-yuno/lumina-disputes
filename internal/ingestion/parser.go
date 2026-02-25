package ingestion

import (
	"strings"

	"github.com/dahernando/lumina-disputes/internal/models"
)

// Parser normalizes raw data from a payment processor into chargebacks.
type Parser interface {
	Format() string
	Parse(data []byte) (ParseResult, error)
}

// ParseResult holds the output of a parse operation.
type ParseResult struct {
	Chargebacks []models.Chargeback
	Errors      []ParseError
}

// ParseError describes a single record-level parse error.
type ParseError struct {
	Record int    `json:"record"`
	Reason string `json:"reason"`
}

// MapReasonCategory maps a raw reason code to a high-level category.
func MapReasonCategory(code string) models.ReasonCategory {
	code = strings.TrimSpace(code)

	switch code {
	case "4837", "4863":
		return models.CategoryFraud
	case "4808":
		return models.CategoryAuthError
	case "4831", "4834":
		return models.CategoryProcessingError
	case "4853", "4855":
		return models.CategoryConsumerDispute
	}

	if strings.HasPrefix(code, "10.") {
		return models.CategoryFraud
	}
	if strings.HasPrefix(code, "11.") {
		return models.CategoryAuthError
	}
	if strings.HasPrefix(code, "12.") {
		return models.CategoryProcessingError
	}
	if strings.HasPrefix(code, "13.") {
		return models.CategoryConsumerDispute
	}

	return models.CategoryConsumerDispute
}
