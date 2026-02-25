package store

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
)

// Store is a thread-safe in-memory store for chargebacks with indexing for fast queries.
type Store struct {
	mu             sync.RWMutex
	chargebacks    []models.Chargeback
	byTxnID        map[string]int // transaction_id -> index (for dedup)
	byCustomer     map[string][]int
	byProcessor    map[string][]int
	byRoute        map[string][]int // "origin->destination" -> indices
	byReasonCat    map[models.ReasonCategory][]int
	byStatus       map[models.Status][]int
	totalTxnCount  int // total legitimate transactions (for chargeback rate calc)
}

func New() *Store {
	return &Store{
		chargebacks: make([]models.Chargeback, 0, 1000),
		byTxnID:     make(map[string]int),
		byCustomer:  make(map[string][]int),
		byProcessor: make(map[string][]int),
		byRoute:     make(map[string][]int),
		byReasonCat: make(map[models.ReasonCategory][]int),
		byStatus:    make(map[models.Status][]int),
	}
}

// SetTotalTransactions sets the total transaction count for rate calculations.
func (s *Store) SetTotalTransactions(count int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.totalTxnCount = count
}

// GetTotalTransactions returns the total transaction count.
func (s *Store) GetTotalTransactions() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.totalTxnCount
}

// Insert adds a chargeback. Returns false if it's a duplicate (same transaction_id).
func (s *Store) Insert(cb models.Chargeback) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.byTxnID[cb.TransactionID]; exists {
		return false, nil // duplicate
	}

	idx := len(s.chargebacks)
	s.chargebacks = append(s.chargebacks, cb)
	s.byTxnID[cb.TransactionID] = idx

	route := routeKey(cb.OriginCity, cb.DestinationCity)
	s.byCustomer[cb.CustomerID] = append(s.byCustomer[cb.CustomerID], idx)
	s.byProcessor[cb.ProcessorID] = append(s.byProcessor[cb.ProcessorID], idx)
	s.byRoute[route] = append(s.byRoute[route], idx)
	s.byReasonCat[cb.ReasonCategory] = append(s.byReasonCat[cb.ReasonCategory], idx)
	s.byStatus[cb.Status] = append(s.byStatus[cb.Status], idx)

	return true, nil
}

// BulkInsert inserts multiple chargebacks. Returns counts of inserted and duplicates.
func (s *Store) BulkInsert(cbs []models.Chargeback) (inserted, duplicates int) {
	for i := range cbs {
		ok, _ := s.Insert(cbs[i])
		if ok {
			inserted++
		} else {
			duplicates++
		}
	}
	return
}

// Count returns total chargebacks stored.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.chargebacks)
}

// QueryFilter holds optional filter parameters.
type QueryFilter struct {
	StartDate       *time.Time
	EndDate         *time.Time
	ProcessorID     *string
	ReasonCategory  *models.ReasonCategory
	Currency        *string
	Status          *models.Status
	CustomerID      *string
	OriginCity      *string
	DestinationCity *string
	CardNetwork     *string
	Limit           int
	Offset          int
}

// Query returns all chargebacks matching the filter (without pagination).
func (s *Store) Query(f QueryFilter) []models.Chargeback {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []models.Chargeback
	for _, cb := range s.chargebacks {
		if matchesFilter(cb, f) {
			results = append(results, cb)
		}
	}
	return results
}

func matchesFilter(cb models.Chargeback, f QueryFilter) bool {
	if f.StartDate != nil && cb.FilingDate.Before(*f.StartDate) {
		return false
	}
	if f.EndDate != nil && cb.FilingDate.After(*f.EndDate) {
		return false
	}
	if f.ProcessorID != nil && cb.ProcessorID != *f.ProcessorID {
		return false
	}
	if f.ReasonCategory != nil && cb.ReasonCategory != *f.ReasonCategory {
		return false
	}
	if f.Currency != nil && cb.Currency != *f.Currency {
		return false
	}
	if f.Status != nil && cb.Status != *f.Status {
		return false
	}
	if f.CustomerID != nil && cb.CustomerID != *f.CustomerID {
		return false
	}
	if f.OriginCity != nil && cb.OriginCity != *f.OriginCity {
		return false
	}
	if f.DestinationCity != nil && cb.DestinationCity != *f.DestinationCity {
		return false
	}
	if f.CardNetwork != nil && cb.CardNetwork != *f.CardNetwork {
		return false
	}
	return true
}

// --- Aggregation types ---

type ReasonCodeAgg struct {
	ReasonCode     string             `json:"reason_code"`
	ReasonCategory models.ReasonCategory `json:"reason_category"`
	Count          int                `json:"count"`
	TotalAmount    float64            `json:"total_amount"`
}

type ProcessorAgg struct {
	ProcessorID    string  `json:"processor_id"`
	Count          int     `json:"count"`
	TotalAmount    float64 `json:"total_amount"`
	ChargebackRate float64 `json:"chargeback_rate"`
}

type TrendPoint struct {
	Period string  `json:"period"` // "2025-01-01" or "2025-W01"
	Count  int     `json:"count"`
	Amount float64 `json:"amount"`
	Rate   float64 `json:"chargeback_rate"`
}

type RouteRisk struct {
	Origin          string  `json:"origin_city"`
	Destination     string  `json:"destination_city"`
	Count           int     `json:"count"`
	TotalAmount     float64 `json:"total_amount"`
	DisputeRate     float64 `json:"dispute_rate"`
	RateVsPlatform  float64 `json:"rate_vs_platform_avg"` // multiplier
}

type RepeatOffender struct {
	CustomerID   string  `json:"customer_id"`
	DisputeCount int     `json:"dispute_count"`
	TotalAmount  float64 `json:"total_amount"`
	ReasonCodes  []string `json:"reason_codes"`
}

type StatusBreakdown struct {
	Status string  `json:"status"`
	Count  int     `json:"count"`
	Pct    float64 `json:"percentage"`
}

// TopReasonCodes returns reason codes sorted by count descending.
func (s *Store) TopReasonCodes(f QueryFilter, limit int) []ReasonCodeAgg {
	cbs := s.Query(f)
	m := make(map[string]*ReasonCodeAgg)
	for _, cb := range cbs {
		key := cb.ReasonCode
		if agg, ok := m[key]; ok {
			agg.Count++
			agg.TotalAmount += cb.Amount
		} else {
			m[key] = &ReasonCodeAgg{
				ReasonCode:     cb.ReasonCode,
				ReasonCategory: cb.ReasonCategory,
				Count:          1,
				TotalAmount:    cb.Amount,
			}
		}
	}

	result := make([]ReasonCodeAgg, 0, len(m))
	for _, v := range m {
		v.TotalAmount = math.Round(v.TotalAmount*100) / 100
		result = append(result, *v)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Count > result[j].Count })

	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result
}

// ChargebacksByProcessor returns aggregations grouped by processor.
func (s *Store) ChargebacksByProcessor(f QueryFilter) []ProcessorAgg {
	cbs := s.Query(f)
	m := make(map[string]*ProcessorAgg)
	for _, cb := range cbs {
		if agg, ok := m[cb.ProcessorID]; ok {
			agg.Count++
			agg.TotalAmount += cb.Amount
		} else {
			m[cb.ProcessorID] = &ProcessorAgg{
				ProcessorID: cb.ProcessorID,
				Count:       1,
				TotalAmount: cb.Amount,
			}
		}
	}

	total := s.GetTotalTransactions()
	result := make([]ProcessorAgg, 0, len(m))
	for _, v := range m {
		v.TotalAmount = math.Round(v.TotalAmount*100) / 100
		if total > 0 {
			v.ChargebackRate = math.Round(float64(v.Count)/float64(total)*10000) / 100
		}
		result = append(result, *v)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Count > result[j].Count })
	return result
}

// Trend returns chargeback counts and amounts grouped by day or week.
func (s *Store) Trend(f QueryFilter, granularity string) []TrendPoint {
	cbs := s.Query(f)
	m := make(map[string]*TrendPoint)

	for _, cb := range cbs {
		var key string
		if granularity == "weekly" {
			y, w := cb.FilingDate.ISOWeek()
			key = fmt.Sprintf("%d-W%02d", y, w)
		} else {
			key = cb.FilingDate.Format("2006-01-02")
		}
		if tp, ok := m[key]; ok {
			tp.Count++
			tp.Amount += cb.Amount
		} else {
			m[key] = &TrendPoint{Period: key, Count: 1, Amount: cb.Amount}
		}
	}

	total := s.GetTotalTransactions()
	result := make([]TrendPoint, 0, len(m))
	for _, v := range m {
		v.Amount = math.Round(v.Amount*100) / 100
		if total > 0 {
			v.Rate = math.Round(float64(v.Count)/float64(total)*10000) / 100
		}
		result = append(result, *v)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Period < result[j].Period })
	return result
}

// RepeatOffenders returns customers with >= minDisputes chargebacks.
func (s *Store) RepeatOffenders(f QueryFilter, minDisputes int) []RepeatOffender {
	cbs := s.Query(f)
	type custData struct {
		count       int
		totalAmount float64
		reasonCodes map[string]bool
	}
	m := make(map[string]*custData)
	for _, cb := range cbs {
		if d, ok := m[cb.CustomerID]; ok {
			d.count++
			d.totalAmount += cb.Amount
			d.reasonCodes[cb.ReasonCode] = true
		} else {
			m[cb.CustomerID] = &custData{
				count:       1,
				totalAmount: cb.Amount,
				reasonCodes: map[string]bool{cb.ReasonCode: true},
			}
		}
	}

	var result []RepeatOffender
	for cid, d := range m {
		if d.count >= minDisputes {
			codes := make([]string, 0, len(d.reasonCodes))
			for c := range d.reasonCodes {
				codes = append(codes, c)
			}
			sort.Strings(codes)
			result = append(result, RepeatOffender{
				CustomerID:   cid,
				DisputeCount: d.count,
				TotalAmount:  math.Round(d.totalAmount*100) / 100,
				ReasonCodes:  codes,
			})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].DisputeCount > result[j].DisputeCount })
	return result
}

// HighRiskRoutes returns routes with dispute rates above the platform average.
func (s *Store) HighRiskRoutes(f QueryFilter) []RouteRisk {
	cbs := s.Query(f)
	type routeData struct {
		origin, dest string
		count        int
		totalAmount  float64
	}
	m := make(map[string]*routeData)
	for _, cb := range cbs {
		key := routeKey(cb.OriginCity, cb.DestinationCity)
		if rd, ok := m[key]; ok {
			rd.count++
			rd.totalAmount += cb.Amount
		} else {
			m[key] = &routeData{
				origin:      cb.OriginCity,
				dest:        cb.DestinationCity,
				count:       1,
				totalAmount: cb.Amount,
			}
		}
	}

	totalRoutes := len(m)
	totalDisputes := len(cbs)
	avgPerRoute := 0.0
	if totalRoutes > 0 {
		avgPerRoute = float64(totalDisputes) / float64(totalRoutes)
	}

	var result []RouteRisk
	for _, rd := range m {
		rate := float64(rd.count)
		rateVsAvg := 0.0
		if avgPerRoute > 0 {
			rateVsAvg = math.Round(rate/avgPerRoute*100) / 100
		}
		result = append(result, RouteRisk{
			Origin:         rd.origin,
			Destination:    rd.dest,
			Count:          rd.count,
			TotalAmount:    math.Round(rd.totalAmount*100) / 100,
			DisputeRate:    rate,
			RateVsPlatform: rateVsAvg,
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Count > result[j].Count })
	return result
}

// RouteSpikeAnalysis compares dispute counts in recent vs prior period for each route.
type RouteSpike struct {
	Origin         string  `json:"origin_city"`
	Destination    string  `json:"destination_city"`
	RecentCount    int     `json:"recent_count"`
	PriorCount     int     `json:"prior_count"`
	ChangePercent  float64 `json:"change_percent"`
}

func (s *Store) RouteSpikeAnalysis(recentDays, priorDays int) []RouteSpike {
	s.mu.RLock()
	defer s.mu.RUnlock()

	now := time.Now()
	recentStart := now.AddDate(0, 0, -recentDays)
	priorStart := recentStart.AddDate(0, 0, -priorDays)

	type counts struct {
		origin, dest        string
		recent, prior int
	}
	m := make(map[string]*counts)

	for _, cb := range s.chargebacks {
		key := routeKey(cb.OriginCity, cb.DestinationCity)
		if _, ok := m[key]; !ok {
			m[key] = &counts{origin: cb.OriginCity, dest: cb.DestinationCity}
		}
		if !cb.FilingDate.Before(recentStart) && !cb.FilingDate.After(now) {
			m[key].recent++
		} else if !cb.FilingDate.Before(priorStart) && cb.FilingDate.Before(recentStart) {
			m[key].prior++
		}
	}

	var result []RouteSpike
	for _, c := range m {
		changePct := 0.0
		if c.prior > 0 {
			changePct = math.Round((float64(c.recent)-float64(c.prior))/float64(c.prior)*10000) / 100
		} else if c.recent > 0 {
			changePct = 100.0
		}
		if changePct > 0 {
			result = append(result, RouteSpike{
				Origin:        c.origin,
				Destination:   c.dest,
				RecentCount:   c.recent,
				PriorCount:    c.prior,
				ChangePercent: changePct,
			})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ChangePercent > result[j].ChangePercent })
	return result
}

// WinRateByCategory returns win rates grouped by reason category.
type WinRateAgg struct {
	Category models.ReasonCategory `json:"reason_category"`
	Total    int                   `json:"total"`
	Won      int                   `json:"won"`
	Lost     int                   `json:"lost"`
	WinRate  float64               `json:"win_rate"`
}

func (s *Store) WinRateByCategory(f QueryFilter) []WinRateAgg {
	cbs := s.Query(f)
	m := make(map[models.ReasonCategory]*WinRateAgg)
	for _, cb := range cbs {
		if cb.Status != models.StatusWon && cb.Status != models.StatusLost {
			continue
		}
		if agg, ok := m[cb.ReasonCategory]; ok {
			agg.Total++
			if cb.Status == models.StatusWon {
				agg.Won++
			} else {
				agg.Lost++
			}
		} else {
			a := &WinRateAgg{Category: cb.ReasonCategory, Total: 1}
			if cb.Status == models.StatusWon {
				a.Won = 1
			} else {
				a.Lost = 1
			}
			m[cb.ReasonCategory] = a
		}
	}

	var result []WinRateAgg
	for _, v := range m {
		if v.Total > 0 {
			v.WinRate = math.Round(float64(v.Won)/float64(v.Total)*10000) / 100
		}
		result = append(result, *v)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].WinRate > result[j].WinRate })
	return result
}

// StatusSummary returns a breakdown of chargebacks by status.
func (s *Store) StatusSummary(f QueryFilter) []StatusBreakdown {
	cbs := s.Query(f)
	m := make(map[models.Status]int)
	for _, cb := range cbs {
		m[cb.Status]++
	}
	total := len(cbs)
	var result []StatusBreakdown
	for status, count := range m {
		pct := 0.0
		if total > 0 {
			pct = math.Round(float64(count)/float64(total)*10000) / 100
		}
		result = append(result, StatusBreakdown{
			Status: string(status),
			Count:  count,
			Pct:    pct,
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Count > result[j].Count })
	return result
}

// GetByID returns a chargeback by its ID.
func (s *Store) GetByID(id string) (models.Chargeback, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, cb := range s.chargebacks {
		if cb.ID == id {
			return cb, true
		}
	}
	return models.Chargeback{}, false
}

// GetAll returns all chargebacks (used for alerting).
func (s *Store) GetAll() []models.Chargeback {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.Chargeback, len(s.chargebacks))
	copy(out, s.chargebacks)
	return out
}

func routeKey(origin, dest string) string {
	return origin + "->" + dest
}
