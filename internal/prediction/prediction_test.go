package prediction

import (
	"testing"

	"github.com/dahernando/lumina-disputes/internal/models"
)

func TestHeuristicPredictor(t *testing.T) {
	tests := []struct {
		name           string
		cb             models.Chargeback
		history        []models.Chargeback
		wantMinRate    float64
		wantMaxRate    float64
		wantConfidence string
		wantMinFactors int
	}{
		{
			name: "fraud dispute no history",
			cb: models.Chargeback{
				ReasonCategory: models.CategoryFraud,
				Amount:         200,
			},
			history:        nil,
			wantMinRate:    0.2,
			wantMaxRate:    0.6,
			wantConfidence: "low",
			wantMinFactors: 2,
		},
		{
			name: "processing error with history",
			cb: models.Chargeback{
				ReasonCategory: models.CategoryProcessingError,
				Amount:         300,
			},
			history: []models.Chargeback{
				{ID: "h1", CustomerID: "c1"},
				{ID: "h2", CustomerID: "c1"},
			},
			wantMinRate:    0.5,
			wantMaxRate:    0.9,
			wantConfidence: "medium",
			wantMinFactors: 1,
		},
		{
			name: "consumer dispute with repeat offender",
			cb: models.Chargeback{
				ReasonCategory: models.CategoryConsumerDispute,
				Amount:         400,
			},
			history: []models.Chargeback{
				{ID: "h1"}, {ID: "h2"}, {ID: "h3"}, {ID: "h4"}, {ID: "h5"},
			},
			wantMinRate:    0.2,
			wantMaxRate:    0.7,
			wantConfidence: "medium",
			wantMinFactors: 2,
		},
		{
			name: "high value fraud",
			cb: models.Chargeback{
				ReasonCategory: models.CategoryFraud,
				Amount:         1500,
			},
			history:        nil,
			wantMinRate:    0.05,
			wantMaxRate:    0.5,
			wantConfidence: "low",
			wantMinFactors: 2,
		},
		{
			name: "auth error first time low amount",
			cb: models.Chargeback{
				ReasonCategory: models.CategoryAuthError,
				Amount:         50,
			},
			history:        nil,
			wantMinRate:    0.4,
			wantMaxRate:    0.95,
			wantConfidence: "low",
			wantMinFactors: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &HeuristicPredictor{}
			got := p.Predict(tt.cb, tt.history)

			if got.EstimatedWinRate < tt.wantMinRate || got.EstimatedWinRate > tt.wantMaxRate {
				t.Errorf("EstimatedWinRate = %v, want between %v and %v",
					got.EstimatedWinRate, tt.wantMinRate, tt.wantMaxRate)
			}
			if got.Confidence != tt.wantConfidence {
				t.Errorf("Confidence = %q, want %q", got.Confidence, tt.wantConfidence)
			}
			if len(got.Factors) < tt.wantMinFactors {
				t.Errorf("len(Factors) = %d, want at least %d; factors: %v",
					len(got.Factors), tt.wantMinFactors, got.Factors)
			}
		})
	}
}
