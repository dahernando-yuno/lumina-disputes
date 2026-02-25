package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// handleListChargebacks handles GET /api/v1/chargebacks.
func (s *Server) handleListChargebacks(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	results := s.store.Query(f)
	total := s.store.Count()
	filtered := len(results)
	filters := filtersAppliedMap(f)

	// Apply offset
	if f.Offset > 0 && f.Offset < len(results) {
		results = results[f.Offset:]
	} else if f.Offset >= len(results) {
		results = nil
	}

	// Apply limit
	if f.Limit > 0 && f.Limit < len(results) {
		results = results[:f.Limit]
	}

	writeEnvelope(w, results, total, filtered, filters)
}

// handleGetChargeback handles GET /api/v1/chargebacks/{id}.
func (s *Server) handleGetChargeback(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	cb, found := s.store.GetByID(id)
	if !found {
		writeError(w, http.StatusNotFound, "chargeback not found")
		return
	}

	writeEnvelope(w, cb, 1, 1, nil)
}
