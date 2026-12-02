package main

// MetricDef describes one comparable indicator. Values are only comparable
// when the supplier reported them under the same Version.
type MetricDef struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Version   string  `json:"version"`
	Direction string  `json:"direction"` // "high" bigger is better, "low" smaller is better
	Weight    float64 `json:"weight"`
}

// MetricValue is a supplier's reported value for a metric, tagged with the
// indicator version it was collected under.
type MetricValue struct {
	MetricID string  `json:"metricId"`
	Version  string  `json:"version"`
	Value    float64 `json:"value"`
}

// Quote is the supplier's commercial offer in its original currency and tax
// period. Normalization converts it to the base currency on an annual basis.
type Quote struct {
	Amount    float64 `json:"amount"`
	Currency  string  `json:"currency"`  // e.g. CNY, USD, EUR
	TaxPeriod string  `json:"taxPeriod"` // month | quarter | year
}

type Supplier struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Quote          Quote         `json:"quote"`
	Qualifications []string      `json:"qualifications"`
	Metrics        []MetricValue `json:"metrics"`
}

// Cell is one supplier x metric comparison result.
type Cell struct {
	MetricID   string   `json:"metricId"`
	Comparable bool     `json:"comparable"`
	Reason     string   `json:"reason,omitempty"` // why it is not comparable
	Raw        *float64 `json:"raw,omitempty"`
	Score      *float64 `json:"score,omitempty"` // 0..100 normalized
}

// SupplierResult is the normalized, scored view of one supplier.
type SupplierResult struct {
	SupplierID   string   `json:"supplierId"`
	Name         string   `json:"name"`
	Qualified    bool     `json:"qualified"`
	MissingQuals []string `json:"missingQuals,omitempty"`
	AnnualCost   *float64 `json:"annualCost,omitempty"` // base currency, annualized
	Cells        []Cell   `json:"cells"`
	TotalScore   *float64 `json:"totalScore,omitempty"` // nil when nothing comparable
	HasMissing   bool     `json:"hasMissing"`
	Rank         int      `json:"rank"`
	Tied         bool     `json:"tied"`
}

// Ranking is one computed ordering. Old rankings are kept in history.
type Ranking struct {
	ID        string             `json:"id"`
	CreatedAt string             `json:"createdAt"`
	Trigger   string             `json:"trigger"` // weights | fx | seed
	Weights   map[string]float64 `json:"weights"`
	Results   []SupplierResult   `json:"results"`
}

// Conclusion is a manual, human-written verdict. Automatic recomputation
// never overwrites it.
type Conclusion struct {
	SupplierID string `json:"supplierId"`
	Text       string `json:"text"`
	UpdatedAt  string `json:"updatedAt"`
}

// TieResolution records a manual ordering inside a tied group.
type TieResolution struct {
	RankingID string   `json:"rankingId"`
	Order     []string `json:"order"` // supplier IDs in preferred order
	Note      string   `json:"note"`
}

// Snapshot is a persisted comparison snapshot with recommendation reasons.
type Snapshot struct {
	ID            string             `json:"id"`
	CreatedAt     string             `json:"createdAt"`
	RankingID     string             `json:"rankingId"`
	Weights       map[string]float64 `json:"weights"`
	Recommended   []string           `json:"recommended"`
	Reasons       map[string]string  `json:"reasons"`
	RiskSummaries map[string]string  `json:"riskSummaries"`
	Results       []SupplierResult   `json:"results"`
}

// State is the whole in-memory store, persisted to data/state.json.
type State struct {
	BaseCurrency   string                   `json:"baseCurrency"`
	RequiredQuals  []string                 `json:"requiredQuals"`
	Metrics        []MetricDef              `json:"metrics"`
	Suppliers      []Supplier               `json:"suppliers"`
	FxRates        map[string]float64       `json:"fxRates"` // currency -> base
	Rankings       []Ranking                `json:"rankings"`
	Conclusions    map[string]Conclusion    `json:"conclusions"`
	TieResolutions map[string]TieResolution `json:"tieResolutions"` // keyed by ranking ID
}
