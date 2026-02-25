package api

import (
	"net/http"
)

// handleListAlerts handles GET /api/v1/alerts.
func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	alertList := s.alerts.Alerts()
	writeEnvelope(w, alertList, len(alertList), len(alertList), nil)
}

// handleEvaluateAlerts handles POST /api/v1/alerts/evaluate.
func (s *Server) handleEvaluateAlerts(w http.ResponseWriter, r *http.Request) {
	newAlerts := s.alerts.EvaluateAll(s.store)
	writeEnvelope(w, newAlerts, len(newAlerts), len(newAlerts), nil)
}
