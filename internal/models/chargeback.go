package models

import "time"

// ReasonCategory groups reason codes into high-level categories.
type ReasonCategory string

const (
	CategoryFraud           ReasonCategory = "fraud"
	CategoryAuthError       ReasonCategory = "authorization_error"
	CategoryProcessingError ReasonCategory = "processing_error"
	CategoryConsumerDispute ReasonCategory = "consumer_dispute"
)

// Status represents the current state of a chargeback.
type Status string

const (
	StatusOpen        Status = "open"
	StatusWon         Status = "won"
	StatusLost        Status = "lost"
	StatusUnderReview Status = "under_review"
)

// Chargeback is the normalized internal representation of a dispute.
type Chargeback struct {
	ID              string         `json:"id"`
	TransactionID   string         `json:"transaction_id"`
	Amount          float64        `json:"amount"`
	Currency        string         `json:"currency"`
	ReasonCode      string         `json:"reason_code"`
	ReasonCategory  ReasonCategory `json:"reason_category"`
	FilingDate      time.Time      `json:"filing_date"`
	DisputeDeadline time.Time      `json:"dispute_deadline"`
	ProcessorID     string         `json:"processor_id"`
	OriginCity      string         `json:"origin_city"`
	DestinationCity string         `json:"destination_city"`
	BookingDate     time.Time      `json:"booking_date"`
	CustomerID      string         `json:"customer_id"`
	Status          Status         `json:"status"`
	CardNetwork     string         `json:"card_network,omitempty"`
	Description     string         `json:"description,omitempty"`
}

// Alert represents a triggered alert condition.
type Alert struct {
	ID          string    `json:"id"`
	Severity    string    `json:"severity"`    // critical, high, medium, low
	Type        string    `json:"type"`        // rate_threshold, repeat_offender, route_spike, deadline_approaching
	Message     string    `json:"message"`
	Details     any       `json:"details"`
	SuggestedAction string `json:"suggested_action"`
	CreatedAt   time.Time `json:"created_at"`
}

// WinRatePrediction holds the prediction result for a dispute outcome.
type WinRatePrediction struct {
	EstimatedWinRate float64 `json:"estimated_win_rate"`
	Confidence       string  `json:"confidence"` // high, medium, low
	Factors          []string `json:"factors"`
}
