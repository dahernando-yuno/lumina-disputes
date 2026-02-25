package api

import (
	"net/http"

	"github.com/dahernando/lumina-disputes/internal/alerts"
	"github.com/dahernando/lumina-disputes/internal/ingestion"
	"github.com/dahernando/lumina-disputes/internal/prediction"
	"github.com/dahernando/lumina-disputes/internal/store"
	"github.com/go-chi/chi/v5"
)

// Server is the HTTP server that exposes the Lumina Disputes API.
type Server struct {
	router    chi.Router
	store     *store.Store
	ingestion *ingestion.Service
	alerts    *alerts.Engine
	predictor prediction.Predictor
}

// NewServer creates and configures a new API server with all routes.
func NewServer(
	s *store.Store,
	ing *ingestion.Service,
	eng *alerts.Engine,
	pred prediction.Predictor,
	docHandler http.HandlerFunc,
	specHandler http.HandlerFunc,
) *Server {
	srv := &Server{
		router:    chi.NewRouter(),
		store:     s,
		ingestion: ing,
		alerts:    eng,
		predictor: pred,
	}

	// Apply middleware in order: Recovery (outermost), Logging, CORS, ContentType (innermost).
	srv.router.Use(RecoveryMiddleware)
	srv.router.Use(LoggingMiddleware)
	srv.router.Use(CORSMiddleware)
	srv.router.Use(ContentTypeMiddleware)

	// Top-level routes.
	srv.router.Get("/health", srv.handleHealth)

	// Docs routes.
	if docHandler != nil {
		srv.router.Get("/docs", docHandler)
	} else {
		srv.router.Get("/docs", func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "documentation not available")
		})
	}
	if specHandler != nil {
		srv.router.Get("/docs/openapi.yaml", specHandler)
	} else {
		srv.router.Get("/docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "openapi spec not available")
		})
	}

	// API v1 routes.
	srv.router.Route("/api/v1", func(r chi.Router) {
		// Ingestion.
		r.Post("/ingest/{format}", srv.handleIngest)

		// Chargebacks.
		r.Get("/chargebacks", srv.handleListChargebacks)
		r.Get("/chargebacks/{id}", srv.handleGetChargeback)

		// Analytics.
		r.Get("/analytics/reason-codes", srv.handleReasonCodes)
		r.Get("/analytics/trends", srv.handleTrends)
		r.Get("/analytics/by-processor", srv.handleByProcessor)
		r.Get("/analytics/repeat-offenders", srv.handleRepeatOffenders)
		r.Get("/analytics/high-risk-routes", srv.handleHighRiskRoutes)
		r.Get("/analytics/route-spikes", srv.handleRouteSpikes)
		r.Get("/analytics/win-rates", srv.handleWinRates)
		r.Get("/analytics/status-summary", srv.handleStatusSummary)

		// Dashboard.
		r.Get("/dashboard", srv.handleDashboard)

		// Alerts.
		r.Get("/alerts", srv.handleListAlerts)
		r.Post("/alerts/evaluate", srv.handleEvaluateAlerts)

		// Prediction.
		r.Post("/predict/win-rate", srv.handlePredictWinRate)
	})

	return srv
}

// ServeHTTP delegates to the chi router.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

// handleHealth returns a simple health check response.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"chargebacks": s.store.Count(),
	})
}
