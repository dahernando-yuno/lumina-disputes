package api

import (
	"math"
	"net/http"
	"strconv"
)

// handleReasonCodes handles GET /api/v1/analytics/reason-codes.
func (s *Server) handleReasonCodes(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	limit := intQueryParam(r, "limit", 10)
	results := s.store.TopReasonCodes(f, limit)
	filters := filtersAppliedMap(f)

	writeEnvelope(w, results, len(results), len(results), filters)
}

// handleTrends handles GET /api/v1/analytics/trends.
func (s *Server) handleTrends(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	granularity := r.URL.Query().Get("granularity")
	if granularity != "weekly" {
		granularity = "daily"
	}
	results := s.store.Trend(f, granularity)
	filters := filtersAppliedMap(f)

	writeEnvelope(w, results, len(results), len(results), filters)
}

// handleByProcessor handles GET /api/v1/analytics/by-processor.
func (s *Server) handleByProcessor(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	results := s.store.ChargebacksByProcessor(f)
	filters := filtersAppliedMap(f)

	writeEnvelope(w, results, len(results), len(results), filters)
}

// handleRepeatOffenders handles GET /api/v1/analytics/repeat-offenders.
func (s *Server) handleRepeatOffenders(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	minDisputes := intQueryParam(r, "min_disputes", 3)
	results := s.store.RepeatOffenders(f, minDisputes)
	filters := filtersAppliedMap(f)

	writeEnvelope(w, results, len(results), len(results), filters)
}

// handleHighRiskRoutes handles GET /api/v1/analytics/high-risk-routes.
func (s *Server) handleHighRiskRoutes(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	results := s.store.HighRiskRoutes(f)
	filters := filtersAppliedMap(f)

	writeEnvelope(w, results, len(results), len(results), filters)
}

// handleRouteSpikes handles GET /api/v1/analytics/route-spikes.
func (s *Server) handleRouteSpikes(w http.ResponseWriter, r *http.Request) {
	recentDays := intQueryParam(r, "recent_days", 30)
	priorDays := intQueryParam(r, "prior_days", 30)
	results := s.store.RouteSpikeAnalysis(recentDays, priorDays)

	writeEnvelope(w, results, len(results), len(results), nil)
}

// handleWinRates handles GET /api/v1/analytics/win-rates.
func (s *Server) handleWinRates(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	results := s.store.WinRateByCategory(f)
	filters := filtersAppliedMap(f)

	writeEnvelope(w, results, len(results), len(results), filters)
}

// handleStatusSummary handles GET /api/v1/analytics/status-summary.
func (s *Server) handleStatusSummary(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	results := s.store.StatusSummary(f)
	filters := filtersAppliedMap(f)

	writeEnvelope(w, results, len(results), len(results), filters)
}

// handleDashboard handles GET /api/v1/dashboard.
func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	f := ParseQueryFilter(r)
	total := s.store.Count()
	totalTxn := s.store.GetTotalTransactions()

	rate := 0.0
	if totalTxn > 0 {
		rate = math.Round(float64(total)/float64(totalTxn)*10000) / 100
	}

	topReasons := s.store.TopReasonCodes(f, 5)
	statusSummary := s.store.StatusSummary(f)
	byProcessor := s.store.ChargebacksByProcessor(f)

	dashboard := map[string]any{
		"total_chargebacks":      total,
		"total_transactions":     totalTxn,
		"chargeback_rate":        rate,
		"top_reason_codes":       topReasons,
		"status_summary":         statusSummary,
		"chargebacks_by_processor": byProcessor,
	}
	filters := filtersAppliedMap(f)

	writeEnvelope(w, dashboard, total, total, filters)
}

// intQueryParam reads an integer query parameter with a default value.
func intQueryParam(r *http.Request, key string, defaultVal int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return defaultVal
	}
	return n
}
