package billing

import (
	"sort"
	"time"
)

// Anomaly is a located difference between the ledger and the provider mock,
// attributable to a single request.
type Anomaly struct {
	RequestID      string `json:"request_id"`
	LedgerMicros   Money  `json:"ledger_micros"`
	ExpectedMicros Money  `json:"expected_micros"`
	DiffMicros     Money  `json:"diff_micros"`
	Hint           string `json:"hint,omitempty"`
}

// ReconcileReport is the pre-settlement (日结前) reconcilable view.
type ReconcileReport struct {
	Date          string              `json:"date"`
	GeneratedAt   time.Time           `json:"generated_at"`
	Details       []Entry             `json:"details"`
	TotalsByKind  map[EntryKind]Money `json:"totals_by_kind"`
	LedgerTotal   Money               `json:"ledger_total_micros"`
	ExpectedTotal Money               `json:"expected_total_micros"`
	DiffTotal     Money               `json:"diff_total_micros"`
	Anomalies     []Anomaly           `json:"anomalies"`
}

// Reconcile builds the reconcilable detail list plus anomaly diffs for a
// billing date, locating every difference to its request id.
func Reconcile(l *Ledger, mock *MockData, date string, now time.Time) *ReconcileReport {
	details := l.SortedEntries(date)
	totals := l.TotalsByKind(date)
	byRequest := l.ByRequest(date)

	expected := map[string]Money{}
	if mock != nil {
		for reqID, amt := range mock.ProviderDaily[date] {
			expected[reqID] = amt
		}
	}

	reqIDs := map[string]bool{}
	for id := range byRequest {
		reqIDs[id] = true
	}
	for id := range expected {
		reqIDs[id] = true
	}

	var anomalies []Anomaly
	var ledgerTotal, expectedTotal Money
	for id := range reqIDs {
		got, want := byRequest[id], expected[id]
		ledgerTotal += got
		expectedTotal += want
		if got != want {
			a := Anomaly{
				RequestID:      id,
				LedgerMicros:   got,
				ExpectedMicros: want,
				DiffMicros:     got - want,
			}
			if mock != nil {
				a.Hint = mock.Anomalies[id]
			}
			anomalies = append(anomalies, a)
		}
	}
	sort.Slice(anomalies, func(i, j int) bool {
		if anomalies[i].DiffMicros == anomalies[j].DiffMicros {
			return anomalies[i].RequestID < anomalies[j].RequestID
		}
		return abs(anomalies[i].DiffMicros) > abs(anomalies[j].DiffMicros)
	})

	return &ReconcileReport{
		Date:          date,
		GeneratedAt:   now,
		Details:       details,
		TotalsByKind:  totals,
		LedgerTotal:   ledgerTotal,
		ExpectedTotal: expectedTotal,
		DiffTotal:     ledgerTotal - expectedTotal,
		Anomalies:     anomalies,
	}
}

func abs(m Money) Money {
	if m < 0 {
		return -m
	}
	return m
}
