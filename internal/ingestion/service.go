package ingestion

import (
	"fmt"

	"github.com/dahernando/lumina-disputes/internal/store"
)

// IngestResult summarizes the outcome of an ingestion operation.
type IngestResult struct {
	Format     string       `json:"format"`
	Received   int          `json:"received"`
	Inserted   int          `json:"inserted"`
	Duplicates int          `json:"duplicates"`
	Errors     []ParseError `json:"errors"`
}

// Service orchestrates parsing and storing chargebacks.
type Service struct {
	parsers map[string]Parser
	store   *store.Store
}

// NewService creates a new ingestion service.
func NewService(s *store.Store) *Service {
	svc := &Service{
		parsers: make(map[string]Parser),
		store:   s,
	}
	svc.Register(&StripeGatewayParser{})
	svc.Register(&AsiaPayParser{})
	svc.Register(&TravelSecureParser{})
	svc.Register(&GlobalPaymentsParser{})
	return svc
}

// Register adds a parser for its format.
func (svc *Service) Register(p Parser) {
	svc.parsers[p.Format()] = p
}

// Ingest parses raw data using the specified format and stores the results.
func (svc *Service) Ingest(format string, data []byte) (IngestResult, error) {
	parser, ok := svc.parsers[format]
	if !ok {
		return IngestResult{}, fmt.Errorf("unknown format: %s", format)
	}

	parsed, err := parser.Parse(data)
	if err != nil {
		return IngestResult{}, fmt.Errorf("parse error: %w", err)
	}

	inserted, dupes := svc.store.BulkInsert(parsed.Chargebacks)

	return IngestResult{
		Format:     format,
		Received:   len(parsed.Chargebacks) + len(parsed.Errors),
		Inserted:   inserted,
		Duplicates: dupes,
		Errors:     parsed.Errors,
	}, nil
}

// Formats returns the list of supported format names.
func (svc *Service) Formats() []string {
	var out []string
	for k := range svc.parsers {
		out = append(out, k)
	}
	return out
}
