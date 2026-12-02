package router

import "time"

type Weights struct {
	Quality float64 `json:"quality"`
	Cost    float64 `json:"cost"`
	Latency float64 `json:"latency"`
	Health  float64 `json:"health"`
}

type Policy struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	Tagline       string             `json:"tagline"`
	Description   string             `json:"description"`
	CreatedAt     time.Time          `json:"created_at"`
	FallbackDepth int                `json:"fallback_depth"`
	TaskWeights   map[string]Weights `json:"task_weights"`
}

type PolicyFile struct {
	ActiveVersion string   `json:"active_version"`
	Versions      []Policy `json:"versions"`
}

type Health struct {
	Status        string  `json:"status"`
	Score         float64 `json:"score"`
	SuccessRate   float64 `json:"success_rate"`
	LatencyFactor float64 `json:"latency_factor"`
}

type Model struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Vendor      string             `json:"vendor"`
	Color       string             `json:"color"`
	Quality     float64            `json:"quality"`
	TaskQuality map[string]float64 `json:"task_quality"`
	LatencyMS   int                `json:"latency_ms"`
	InputCost   float64            `json:"input_cost_per_million"`
	OutputCost  float64            `json:"output_cost_per_million"`
	MaxContext  int                `json:"max_context"`
	Supports    []string           `json:"supports"`
	Health      Health             `json:"health"`
	Summary     string             `json:"summary"`
}

func (m Model) SupportsTask(task string) bool {
	for _, item := range m.Supports {
		if item == task {
			return true
		}
	}
	return false
}

func (m Model) QualityFor(task string) float64 {
	if q, ok := m.TaskQuality[task]; ok {
		return q
	}
	return m.Quality
}

type Task struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	OutputTokens int    `json:"output_tokens"`
	Accent       string `json:"accent"`
}

type RouteRequest struct {
	TaskType        string  `json:"task_type"`
	ContextTokens   int     `json:"context_tokens"`
	CostCap         float64 `json:"cost_cap"`
	SimulateFailure bool    `json:"simulate_failure"`
}

type CandidateScore struct {
	ModelID          string   `json:"model_id"`
	Name             string   `json:"name"`
	Vendor           string   `json:"vendor"`
	Color            string   `json:"color"`
	Eligible         bool     `json:"eligible"`
	RejectionReasons []string `json:"rejection_reasons,omitempty"`
	QualityRaw       float64  `json:"quality_raw"`
	QualityScore     float64  `json:"quality_score"`
	CostRaw          float64  `json:"cost_raw"`
	CostScore        float64  `json:"cost_score"`
	LatencyRaw       float64  `json:"latency_raw"`
	LatencyScore     float64  `json:"latency_score"`
	HealthRaw        float64  `json:"health_raw"`
	HealthScore      float64  `json:"health_score"`
	HealthStatus     string   `json:"health_status"`
	TotalScore       float64  `json:"total_score"`
	EstimatedCost    float64  `json:"estimated_cost"`
	Rank             int      `json:"rank"`
}

type Attempt struct {
	ModelID      string `json:"model_id"`
	ModelName    string `json:"model_name"`
	Status       string `json:"status"`
	LatencyMS    int    `json:"latency_ms"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
	Response     string `json:"response"`
	FinishReason string `json:"finish_reason"`
	Error        string `json:"error,omitempty"`
}

type Decision struct {
	ID            string           `json:"id"`
	CreatedAt     time.Time        `json:"created_at"`
	Status        string           `json:"status"`
	PolicyVersion string           `json:"policy_version"`
	PolicyName    string           `json:"policy_name"`
	Weights       Weights          `json:"weights"`
	Request       RouteRequest     `json:"request"`
	Primary       string           `json:"primary"`
	PrimaryName   string           `json:"primary_name"`
	FallbackChain []string         `json:"fallback_chain"`
	FallbackNames []string         `json:"fallback_names"`
	Reasons       []string         `json:"reasons"`
	Summary       string           `json:"summary"`
	Candidates    []CandidateScore `json:"candidates"`
	Attempts      []Attempt        `json:"attempts"`
	Selected      string           `json:"selected"`
	SelectedName  string           `json:"selected_name"`
	FallbackUsed  bool             `json:"fallback_used"`
	EstimatedCost float64          `json:"estimated_cost"`
	ActualCost    float64          `json:"actual_cost"`
}

type HistoryFile struct {
	UpdatedAt time.Time  `json:"updated_at"`
	Decisions []Decision `json:"decisions"`
}

type Comparison struct {
	Left           Decision `json:"left"`
	Right          Decision `json:"right"`
	PrimaryChanged bool     `json:"primary_changed"`
	ChainChanged   bool     `json:"chain_changed"`
	AddedModels    []string `json:"added_models"`
	RemovedModels  []string `json:"removed_models"`
	SharedModels   []string `json:"shared_models"`
	Summary        string   `json:"summary"`
}
