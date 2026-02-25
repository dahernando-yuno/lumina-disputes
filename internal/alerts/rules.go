package alerts

import (
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// alertID generates a deterministic, dedup-safe alert ID from type and key.
func alertID(alertType, key string) string {
	h := sha256.Sum256([]byte(alertType + ":" + key))
	return fmt.Sprintf("%x", h[:12])
}

// ---------------------------------------------------------------------------
// RateThresholdRule — fires when the overall chargeback rate exceeds a threshold.
// ---------------------------------------------------------------------------

// RateThresholdRule fires a critical alert when the chargeback rate
// (chargebacks / total transactions) exceeds Threshold.
type RateThresholdRule struct {
	Threshold float64 // default 0.015 (1.5%)
}

func (r *RateThresholdRule) Evaluate(s *store.Store) []models.Alert {
	totalTxn := s.GetTotalTransactions()
	if totalTxn == 0 {
		return nil
	}

	rate := float64(s.Count()) / float64(totalTxn)
	if rate <= r.Threshold {
		return nil
	}

	return []models.Alert{
		{
			ID:       alertID("rate_threshold", fmt.Sprintf("%.6f", rate)),
			Severity: "critical",
			Type:     "rate_threshold",
			Message: fmt.Sprintf(
				"Chargeback rate of %.2f%% exceeds threshold of %.2f%%",
				rate*100, r.Threshold*100,
			),
			SuggestedAction: "Review recent chargebacks and identify common patterns",
			CreatedAt:       time.Now(),
		},
	}
}

// ---------------------------------------------------------------------------
// RepeatOffenderRule — fires for each customer with >= MinDisputes chargebacks.
// ---------------------------------------------------------------------------

// RepeatOffenderRule fires a high-severity alert for every customer that has
// accumulated at least MinDisputes chargebacks.
type RepeatOffenderRule struct {
	MinDisputes int // default 3
}

func (r *RepeatOffenderRule) Evaluate(s *store.Store) []models.Alert {
	offenders := s.RepeatOffenders(store.QueryFilter{}, r.MinDisputes)
	if len(offenders) == 0 {
		return nil
	}

	alerts := make([]models.Alert, 0, len(offenders))
	for _, o := range offenders {
		alerts = append(alerts, models.Alert{
			ID:       alertID("repeat_offender", o.CustomerID),
			Severity: "high",
			Type:     "repeat_offender",
			Message: fmt.Sprintf(
				"Customer %s has %d disputes totaling $%.2f",
				o.CustomerID, o.DisputeCount, o.TotalAmount,
			),
			SuggestedAction: "Review customer transaction history and consider flagging account",
			CreatedAt:       time.Now(),
		})
	}
	return alerts
}

// ---------------------------------------------------------------------------
// RouteSpikeRule — fires when a route's dispute count spikes beyond a threshold %.
// ---------------------------------------------------------------------------

// RouteSpikeRule fires a high-severity alert for any route whose dispute count
// increased by more than Threshold percent between the prior and recent periods.
type RouteSpikeRule struct {
	Threshold float64 // default 100.0 (100%)
}

func (r *RouteSpikeRule) Evaluate(s *store.Store) []models.Alert {
	spikes := s.RouteSpikeAnalysis(30, 30)
	if len(spikes) == 0 {
		return nil
	}

	var alerts []models.Alert
	for _, sp := range spikes {
		if sp.ChangePercent <= r.Threshold {
			continue
		}
		alerts = append(alerts, models.Alert{
			ID:       alertID("route_spike", sp.Origin+"->"+sp.Destination),
			Severity: "high",
			Type:     "route_spike",
			Message: fmt.Sprintf(
				"Route %s->%s disputes spiked %.0f%% (from %d to %d)",
				sp.Origin, sp.Destination, sp.ChangePercent,
				sp.PriorCount, sp.RecentCount,
			),
			SuggestedAction: "Investigate booking patterns on this route",
			CreatedAt:       time.Now(),
		})
	}
	return alerts
}

// ---------------------------------------------------------------------------
// DeadlineApproachingRule — fires for open chargebacks whose deadline is near.
// ---------------------------------------------------------------------------

// DeadlineApproachingRule fires a critical alert for every open chargeback
// whose DisputeDeadline falls within HoursThreshold hours from now.
type DeadlineApproachingRule struct {
	HoursThreshold float64 // default 48
}

func (r *DeadlineApproachingRule) Evaluate(s *store.Store) []models.Alert {
	now := time.Now()
	cutoff := now.Add(time.Duration(r.HoursThreshold) * time.Hour)
	all := s.GetAll()

	var alerts []models.Alert
	for _, cb := range all {
		if cb.Status != models.StatusOpen {
			continue
		}
		if cb.DisputeDeadline.Before(now) || cb.DisputeDeadline.After(cutoff) {
			continue
		}
		hoursLeft := cb.DisputeDeadline.Sub(now).Hours()
		alerts = append(alerts, models.Alert{
			ID:       alertID("deadline_approaching", cb.ID),
			Severity: "critical",
			Type:     "deadline_approaching",
			Message: fmt.Sprintf(
				"Dispute %s deadline in %.0fh — response required",
				cb.ID, hoursLeft,
			),
			SuggestedAction: "Prioritize gathering evidence for this dispute immediately",
			CreatedAt:       time.Now(),
		})
	}
	return alerts
}

// ---------------------------------------------------------------------------
// NewEngineWithDefaults creates an Engine pre-loaded with all four default rules.
// ---------------------------------------------------------------------------

func NewEngineWithDefaults() *Engine {
	e := NewEngine()
	e.rules = append(e.rules,
		&RateThresholdRule{Threshold: 0.015},
		&RepeatOffenderRule{MinDisputes: 3},
		&RouteSpikeRule{Threshold: 100.0},
		&DeadlineApproachingRule{HoursThreshold: 48},
	)
	return e
}
