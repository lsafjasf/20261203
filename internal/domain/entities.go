package domain

import "time"

type Dataset struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Version     string      `json:"version"`
	Revision    int         `json:"revision"`
	Seed        string      `json:"seed"`
	BaseRows    int         `json:"baseRows"`
	UpdatedAt   time.Time   `json:"updatedAt"`
	Dimensions  []Dimension `json:"dimensions"`
	Measures    []Measure   `json:"measures"`
	Rows        []Row       `json:"rows"`
}

type Dimension struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Kind            string   `json:"kind"`
	AvailableLevels []string `json:"availableLevels"`
	Levels          []string `json:"levels"`
	Version         string   `json:"version"`
}

type Measure struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Unit         string   `json:"unit"`
	Kind         string   `json:"kind"`
	Aggregations []string `json:"aggregations"`
}

type Row struct {
	Paths  map[string][]string `json:"paths"`
	Values map[string]float64  `json:"values"`
}

type Goal struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Version     string    `json:"version"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Note        string    `json:"note"`
}

type Aggregation struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Context struct {
	DatasetID        string `json:"datasetId"`
	DataVersion      string `json:"dataVersion"`
	DimensionID      string `json:"dimensionId"`
	DimensionVersion string `json:"dimensionVersion"`
	Level            string `json:"level"`
	GoalID           string `json:"goalId"`
	GoalVersion      string `json:"goalVersion"`
	MeasureID        string `json:"measureId"`
	Aggregation      string `json:"aggregation"`
}

func (c Context) LogicalKey() string {
	return c.DatasetID + "|" + c.DimensionID + "|" + c.Level + "|" +
		c.GoalID + "|" + c.MeasureID + "|" + c.Aggregation
}

func (c Context) Key() string {
	return c.LogicalKey() + "|" + c.DataVersion + "|" + c.DimensionVersion + "|" + c.GoalVersion
}

type Factor struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type Explanation struct {
	Dimension   Factor `json:"dimension"`
	Goal        Factor `json:"goal"`
	Aggregation Factor `json:"aggregation"`
	Sample      Factor `json:"sample"`
	Verdict     string `json:"verdict"`
}

type ChartChoice struct {
	ChartType  string   `json:"chartType"`
	Name       string   `json:"name"`
	Conditions []string `json:"conditions"`
	Rationale  string   `json:"rationale"`
}

type Evaluation struct {
	ChartType  string   `json:"chartType"`
	Name       string   `json:"name"`
	Applicable bool     `json:"applicable"`
	Score      int      `json:"score"`
	Reasons    []string `json:"reasons"`
	Blockers   []string `json:"blockers"`
	SampleSize int      `json:"sampleSize"`
	GroupCount int      `json:"groupCount"`
}

type Point struct {
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type Preview struct {
	ChartType   string    `json:"chartType"`
	Labels      []string  `json:"labels"`
	Values      []float64 `json:"values"`
	Points      []Point   `json:"points,omitempty"`
	Metric      string    `json:"metric"`
	Unit        string    `json:"unit"`
	Aggregation string    `json:"aggregation"`
	Note        string    `json:"note"`
}

type Invalidation struct {
	Reason  string    `json:"reason"`
	EventID string    `json:"eventId"`
	At      time.Time `json:"at"`
}

type Recommendation struct {
	ID            string        `json:"id"`
	Context       Context       `json:"context"`
	Status        string        `json:"status"`
	Outcome       string        `json:"outcome"`
	Chosen        *ChartChoice  `json:"chosen,omitempty"`
	Score         int           `json:"score"`
	SampleSize    int           `json:"sampleSize"`
	GroupCount    int           `json:"groupCount"`
	Evaluations   []Evaluation  `json:"evaluations"`
	Explanation   Explanation   `json:"explanation"`
	Preview       *Preview      `json:"preview,omitempty"`
	CreatedAt     time.Time     `json:"createdAt"`
	InvalidatedAt *time.Time    `json:"invalidatedAt,omitempty"`
	Invalidation  *Invalidation `json:"invalidation,omitempty"`
	Supersedes    string        `json:"supersedes,omitempty"`
	SupersededBy  string        `json:"supersededBy,omitempty"`
	Generation    int           `json:"generation"`
}

type Lock struct {
	ID               string     `json:"id"`
	RecommendationID string     `json:"recommendationId"`
	ChartType        string     `json:"chartType"`
	ChartName        string     `json:"chartName"`
	Reason           string     `json:"reason"`
	Context          Context    `json:"context"`
	CreatedAt        time.Time  `json:"createdAt"`
	ReleasedAt       *time.Time `json:"releasedAt,omitempty"`
	Status           string     `json:"status"`
	StatusDetail     string     `json:"statusDetail,omitempty"`
}

type Event struct {
	ID             string    `json:"id"`
	Type           string    `json:"type"`
	Summary        string    `json:"summary"`
	At             time.Time `json:"at"`
	DatasetID      string    `json:"datasetId,omitempty"`
	DimensionID    string    `json:"dimensionId,omitempty"`
	GoalID         string    `json:"goalId,omitempty"`
	InvalidatedIDs []string  `json:"invalidatedIds,omitempty"`
}
