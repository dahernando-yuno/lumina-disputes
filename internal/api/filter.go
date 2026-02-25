package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// parseTime tries RFC3339 first, then date-only format.
func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	if err == nil {
		return t, true
	}
	t, err = time.Parse("2006-01-02", s)
	if err == nil {
		return t, true
	}
	return time.Time{}, false
}

// ParseQueryFilter reads URL query parameters and builds a store.QueryFilter.
func ParseQueryFilter(r *http.Request) store.QueryFilter {
	q := r.URL.Query()
	var f store.QueryFilter

	if v := q.Get("start_date"); v != "" {
		if t, ok := parseTime(v); ok {
			f.StartDate = &t
		}
	}
	if v := q.Get("end_date"); v != "" {
		if t, ok := parseTime(v); ok {
			f.EndDate = &t
		}
	}
	if v := q.Get("processor"); v != "" {
		f.ProcessorID = &v
	}
	if v := q.Get("reason_category"); v != "" {
		rc := models.ReasonCategory(v)
		f.ReasonCategory = &rc
	}
	if v := q.Get("currency"); v != "" {
		f.Currency = &v
	}
	if v := q.Get("status"); v != "" {
		s := models.Status(v)
		f.Status = &s
	}
	if v := q.Get("customer_id"); v != "" {
		f.CustomerID = &v
	}
	if v := q.Get("origin"); v != "" {
		f.OriginCity = &v
	}
	if v := q.Get("destination"); v != "" {
		f.DestinationCity = &v
	}
	if v := q.Get("card_network"); v != "" {
		f.CardNetwork = &v
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			f.Offset = n
		}
	}

	return f
}

// filtersAppliedMap converts a QueryFilter into a map of applied filter names to values
// for inclusion in the response envelope.
func filtersAppliedMap(f store.QueryFilter) map[string]string {
	m := make(map[string]string)
	if f.StartDate != nil {
		m["start_date"] = f.StartDate.Format(time.RFC3339)
	}
	if f.EndDate != nil {
		m["end_date"] = f.EndDate.Format(time.RFC3339)
	}
	if f.ProcessorID != nil {
		m["processor"] = *f.ProcessorID
	}
	if f.ReasonCategory != nil {
		m["reason_category"] = string(*f.ReasonCategory)
	}
	if f.Currency != nil {
		m["currency"] = *f.Currency
	}
	if f.Status != nil {
		m["status"] = string(*f.Status)
	}
	if f.CustomerID != nil {
		m["customer_id"] = *f.CustomerID
	}
	if f.OriginCity != nil {
		m["origin"] = *f.OriginCity
	}
	if f.DestinationCity != nil {
		m["destination"] = *f.DestinationCity
	}
	if f.CardNetwork != nil {
		m["card_network"] = *f.CardNetwork
	}
	if len(m) == 0 {
		return nil
	}
	return m
}
