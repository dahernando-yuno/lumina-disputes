package prediction

import (
	"github.com/dahernando/lumina-disputes/internal/models"
)

// Predictor predicts win rates for chargebacks.
type Predictor interface {
	Predict(cb models.Chargeback, history []models.Chargeback) models.WinRatePrediction
}

// HeuristicPredictor uses simple heuristics to estimate win rates.
type HeuristicPredictor struct{}

// Predict estimates the win rate for a chargeback based on its attributes and customer history.
func (p *HeuristicPredictor) Predict(cb models.Chargeback, history []models.Chargeback) models.WinRatePrediction {
	winRate := 0.5
	confidence := "medium"
	var factors []string

	// Factor: reason category.
	switch cb.ReasonCategory {
	case models.CategoryFraud:
		winRate -= 0.2
		factors = append(factors, "fraud disputes are harder to win")
	case models.CategoryProcessingError:
		winRate += 0.15
		factors = append(factors, "processing errors are often winnable with documentation")
	case models.CategoryAuthError:
		winRate += 0.1
		factors = append(factors, "authorization errors have moderate win rates")
	case models.CategoryConsumerDispute:
		winRate += 0.05
		factors = append(factors, "consumer disputes depend on evidence quality")
	}

	// Factor: customer history (repeat offenders are harder).
	if len(history) > 3 {
		winRate -= 0.1
		factors = append(factors, "customer has multiple prior disputes")
	} else if len(history) == 0 {
		winRate += 0.1
		factors = append(factors, "first-time dispute from this customer")
	}

	// Factor: amount.
	if cb.Amount > 1000 {
		winRate -= 0.05
		factors = append(factors, "high-value dispute receives more scrutiny")
	}

	// Clamp win rate.
	if winRate < 0.05 {
		winRate = 0.05
	}
	if winRate > 0.95 {
		winRate = 0.95
	}

	// Determine confidence.
	if len(history) > 5 {
		confidence = "high"
	} else if len(history) == 0 {
		confidence = "low"
	}

	return models.WinRatePrediction{
		EstimatedWinRate: winRate,
		Confidence:       confidence,
		Factors:          factors,
	}
}
