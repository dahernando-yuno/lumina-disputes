package api

import (
	"encoding/json"
	"net/http"

	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// handlePredictWinRate handles POST /api/v1/predict/win-rate.
func (s *Server) handlePredictWinRate(w http.ResponseWriter, r *http.Request) {
	var cb models.Chargeback
	if err := json.NewDecoder(r.Body).Decode(&cb); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	defer r.Body.Close()

	// Get customer dispute history from the store.
	var history []models.Chargeback
	if cb.CustomerID != "" {
		history = s.store.Query(store.QueryFilter{
			CustomerID: &cb.CustomerID,
		})
	}

	pred := s.predictor.Predict(cb, history)
	writeEnvelope(w, pred, 1, 1, nil)
}
