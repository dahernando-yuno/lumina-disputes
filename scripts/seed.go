package seed

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/dahernando/lumina-disputes/internal/models"
	"github.com/dahernando/lumina-disputes/internal/store"
)

// route is an origin-destination pair.
type route struct {
	Origin      string
	Destination string
}

// reasonDef maps a category to its possible reason codes.
type reasonDef struct {
	Category models.ReasonCategory
	Codes    []string
}

// Generate creates 520+ deterministic seed chargebacks and loads them into the store.
func Generate(s *store.Store) {
	rng := rand.New(rand.NewSource(42))

	// --- Static data ---

	routes := []route{
		{"Bangkok", "Singapore"},
		{"Manila", "Tokyo"},
		{"Jakarta", "Bali"},
		{"KualaLumpur", "Bangkok"},
		{"Singapore", "Manila"},
		{"HoChiMinhCity", "Bangkok"},
		{"Hanoi", "Singapore"},
		{"Jakarta", "KualaLumpur"},
		{"Manila", "HongKong"},
		{"Bangkok", "Tokyo"},
		{"Singapore", "Jakarta"},
		{"Bali", "Singapore"},
		{"PhnomPenh", "Bangkok"},
		{"KualaLumpur", "Singapore"},
		{"Bangkok", "Manila"},
		{"Tokyo", "Manila"},
		{"HongKong", "Bangkok"},
		{"Singapore", "Hanoi"},
		{"Jakarta", "Bangkok"},
		{"Manila", "Singapore"},
	}

	reasons := []reasonDef{
		{models.CategoryFraud, []string{"10.4", "4837", "4863"}},
		{models.CategoryConsumerDispute, []string{"13.1", "4853", "4855"}},
		{models.CategoryProcessingError, []string{"12.1", "4831", "4834"}},
		{models.CategoryAuthError, []string{"11.1", "4808"}},
	}
	// Cumulative weights for reason selection: fraud 50%, consumer 25%, processing 15%, auth 10%.
	reasonWeights := []int{50, 75, 90, 100}

	// Processor distribution: a ~40%, b ~25%, c ~20%, d ~15%.
	processors := []string{"processor_a", "processor_b", "processor_c", "processor_d"}
	processorWeights := []int{40, 65, 85, 100}

	// Status distribution: lost 40%, open 30%, won 20%, under_review 10%.
	statuses := []models.Status{models.StatusLost, models.StatusOpen, models.StatusWon, models.StatusUnderReview}
	statusWeights := []int{40, 70, 90, 100}

	// Currency distribution: USD 40%, SGD 20%, THB 20%, PHP 10%, MYR 10%.
	currencies := []string{"USD", "SGD", "THB", "PHP", "MYR"}
	currencyWeights := []int{40, 60, 80, 90, 100}

	// Card network distribution: visa 40%, mastercard 30%, amex 15%, discover 15%.
	cardNetworks := []string{"visa", "mastercard", "amex", "discover"}
	cardNetworkWeights := []int{40, 70, 85, 100}

	descriptions := []string{
		"Unauthorized charge",
		"Service not received",
		"Duplicate charge",
		"Incorrect amount billed",
		"Cancelled booking not refunded",
		"Fraudulent transaction",
		"Flight not as described",
		"Hotel booking mismatch",
		"Charged after cancellation",
		"Card used without consent",
	}

	// Time span: Aug 2025 to Jan 2026 (6 months).
	startDate := time.Date(2025, time.August, 1, 0, 0, 0, 0, time.UTC)

	// Helper: pick index from cumulative weight table.
	pickWeighted := func(weights []int) int {
		r := rng.Intn(100)
		for i, w := range weights {
			if r < w {
				return i
			}
		}
		return len(weights) - 1
	}

	// --- Build customer assignment plan ---
	// 15 repeat offenders (cust-R001..R015), each 3-8 disputes.
	// 50 regular customers (cust-001..050), each 1-3 disputes.
	type custPlan struct {
		id    string
		count int
	}
	var plans []custPlan

	for i := 1; i <= 15; i++ {
		count := 3 + rng.Intn(6) // 3..8
		plans = append(plans, custPlan{
			id:    fmt.Sprintf("cust-R%03d", i),
			count: count,
		})
	}
	for i := 1; i <= 50; i++ {
		count := 1 + rng.Intn(3) // 1..3
		plans = append(plans, custPlan{
			id:    fmt.Sprintf("cust-%03d", i),
			count: count,
		})
	}

	// Flatten into a slice of customer IDs to assign, then shuffle.
	var customerSlots []string
	for _, p := range plans {
		for j := 0; j < p.count; j++ {
			customerSlots = append(customerSlots, p.id)
		}
	}
	rng.Shuffle(len(customerSlots), func(i, j int) {
		customerSlots[i], customerSlots[j] = customerSlots[j], customerSlots[i]
	})

	// Ensure we have at least 520 slots. Pad with additional regular-customer disputes if needed.
	for len(customerSlots) < 520 {
		custIdx := rng.Intn(50) + 1
		customerSlots = append(customerSlots, fmt.Sprintf("cust-%03d", custIdx))
	}

	totalRecords := len(customerSlots)

	// --- Month volume distribution with temporal spike ---
	// Months 1-2 (Aug-Sep) baseline, months 3-4 middle, months 5-6 (Dec-Jan) ~150% of baseline.
	// We assign each record a month, then pick a random day within that month.
	// Relative weights: Aug=1.0, Sep=1.0, Oct=1.2, Nov=1.2, Dec=1.5, Jan=1.5
	// Total weight = 7.4. For 520 records: Aug~70, Sep~70, Oct~84, Nov~84, Dec~106, Jan~106
	monthWeights := []float64{1.0, 1.0, 1.2, 1.2, 1.5, 1.5}
	totalWeight := 0.0
	for _, w := range monthWeights {
		totalWeight += w
	}

	// Compute how many records per month.
	monthCounts := make([]int, 6)
	assigned := 0
	for i := 0; i < 5; i++ {
		monthCounts[i] = int(float64(totalRecords) * monthWeights[i] / totalWeight)
		assigned += monthCounts[i]
	}
	monthCounts[5] = totalRecords - assigned // remainder goes to last month

	// Map month index to (year, month).
	monthDefs := []struct {
		year  int
		month time.Month
	}{
		{2025, time.August},
		{2025, time.September},
		{2025, time.October},
		{2025, time.November},
		{2025, time.December},
		{2026, time.January},
	}

	// Pre-generate a filing date for each record in order, grouped by month.
	filingDates := make([]time.Time, 0, totalRecords)
	for mi, mc := range monthCounts {
		y := monthDefs[mi].year
		m := monthDefs[mi].month
		// Days in month.
		firstDay := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
		lastDay := firstDay.AddDate(0, 1, -1)
		daysInMonth := lastDay.Day()
		for j := 0; j < mc; j++ {
			day := 1 + rng.Intn(daysInMonth)
			hour := rng.Intn(24)
			minute := rng.Intn(60)
			filingDates = append(filingDates, time.Date(y, m, day, hour, minute, 0, 0, time.UTC))
		}
	}

	// Shuffle filing dates to distribute them randomly across the customer slots.
	rng.Shuffle(len(filingDates), func(i, j int) {
		filingDates[i], filingDates[j] = filingDates[j], filingDates[i]
	})

	// --- Generate chargebacks ---
	_ = startDate // used conceptually above

	chargebacks := make([]models.Chargeback, totalRecords)
	for i := 0; i < totalRecords; i++ {
		filingDate := filingDates[i]

		// Booking date: 7-60 days before filing.
		bookingOffset := 7 + rng.Intn(54) // 7..60
		bookingDate := filingDate.AddDate(0, 0, -bookingOffset)

		// Dispute deadline: 30-90 days after filing.
		deadlineOffset := 30 + rng.Intn(61) // 30..90
		disputeDeadline := filingDate.AddDate(0, 0, deadlineOffset)

		// Pick attributes via weighted selection.
		ri := pickWeighted(reasonWeights)
		reason := reasons[ri]
		reasonCode := reason.Codes[rng.Intn(len(reason.Codes))]

		pi := pickWeighted(processorWeights)
		processor := processors[pi]

		si := pickWeighted(statusWeights)
		status := statuses[si]

		ci := pickWeighted(currencyWeights)
		currency := currencies[ci]

		ni := pickWeighted(cardNetworkWeights)
		cardNetwork := cardNetworks[ni]

		rt := routes[rng.Intn(len(routes))]

		// Amount: $20-$2000.
		amount := 20.0 + rng.Float64()*1980.0
		amount = float64(int(amount*100)) / 100 // round to 2 decimals

		description := descriptions[rng.Intn(len(descriptions))]

		chargebacks[i] = models.Chargeback{
			ID:              fmt.Sprintf("cb-SEED-%04d", i+1),
			TransactionID:   fmt.Sprintf("txn-SEED-%04d", i+1),
			Amount:          amount,
			Currency:        currency,
			ReasonCode:      reasonCode,
			ReasonCategory:  reason.Category,
			FilingDate:      filingDate,
			DisputeDeadline: disputeDeadline,
			ProcessorID:     processor,
			OriginCity:      rt.Origin,
			DestinationCity: rt.Destination,
			BookingDate:     bookingDate,
			CustomerID:      customerSlots[i],
			Status:          status,
			CardNetwork:     cardNetwork,
			Description:     description,
		}
	}

	s.BulkInsert(chargebacks)
	s.SetTotalTransactions(25000)
}
