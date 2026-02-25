package alerts

import (
	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// Engine evaluates alert rules against the chargeback store.
type Engine struct {
	alerts []models.Alert
	rules  []Rule
}

// Rule defines an alert evaluation rule.
type Rule interface {
	Evaluate(s *store.Store) []models.Alert
}

// NewEngine creates a new alert engine with default rules.
func NewEngine() *Engine {
	return &Engine{
		alerts: make([]models.Alert, 0),
		rules:  make([]Rule, 0),
	}
}

// Alerts returns all previously triggered alerts.
func (e *Engine) Alerts() []models.Alert {
	return e.alerts
}

// EvaluateAll runs all rules against the store and appends any new alerts.
func (e *Engine) EvaluateAll(s *store.Store) []models.Alert {
	var newAlerts []models.Alert
	for _, rule := range e.rules {
		newAlerts = append(newAlerts, rule.Evaluate(s)...)
	}
	e.alerts = append(e.alerts, newAlerts...)
	return newAlerts
}
