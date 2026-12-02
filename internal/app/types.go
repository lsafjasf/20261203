package app

import (
	"fmt"
	"net/http"
	"time"

	"chartadvisor/internal/catalog"
	"chartadvisor/internal/domain"
)

type AppError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
}

func (e *AppError) Error() string {
	return e.Message
}

func errorf(status int, code, format string, args ...any) *AppError {
	return &AppError{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

func BadRequest(code, format string, args ...any) *AppError {
	return errorf(http.StatusBadRequest, code, format, args...)
}

type GenerateRequest struct {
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

type RefreshRequest struct {
	Seed     string `json:"seed"`
	RowCount int    `json:"rowCount"`
}

type DimensionUpdateRequest struct {
	Levels []string `json:"levels"`
	Note   string   `json:"note"`
}

type GoalUpdateRequest struct {
	Description string `json:"description"`
	Note        string `json:"note"`
}

type LockRequest struct {
	RecommendationID string `json:"recommendationId"`
	ChartType        string `json:"chartType"`
	Reason           string `json:"reason"`
}

type DatasetView struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Version     string             `json:"version"`
	Revision    int                `json:"revision"`
	UpdatedAt   time.Time          `json:"updatedAt"`
	RowCount    int                `json:"rowCount"`
	Dimensions  []domain.Dimension `json:"dimensions"`
	Measures    []domain.Measure   `json:"measures"`
}

type PolicyView struct {
	MinRecommendationSamples int    `json:"minRecommendationSamples"`
	MaxPreviewGroups         int    `json:"maxPreviewGroups"`
	VersionRule              string `json:"versionRule"`
	SampleRule               string `json:"sampleRule"`
}

type Meta struct {
	App          string               `json:"app"`
	GeneratedAt  time.Time            `json:"generatedAt"`
	Datasets     []DatasetView        `json:"datasets"`
	Goals        []domain.Goal        `json:"goals"`
	Aggregations []domain.Aggregation `json:"aggregations"`
	Catalog      catalog.Response     `json:"catalog"`
	Policy       PolicyView           `json:"policy"`
}

type RecommendationSummary struct {
	ID         string         `json:"id"`
	Context    domain.Context `json:"context"`
	Outcome    string         `json:"outcome"`
	ChartType  string         `json:"chartType,omitempty"`
	ChartName  string         `json:"chartName,omitempty"`
	Score      int            `json:"score"`
	SampleSize int            `json:"sampleSize"`
	GroupCount int            `json:"groupCount"`
	CreatedAt  time.Time      `json:"createdAt"`
}

type LockSummary struct {
	ID               string         `json:"id"`
	RecommendationID string         `json:"recommendationId"`
	ChartType        string         `json:"chartType"`
	ChartName        string         `json:"chartName"`
	Reason           string         `json:"reason"`
	Context          domain.Context `json:"context"`
	Status           string         `json:"status"`
	StatusDetail     string         `json:"statusDetail,omitempty"`
	CreatedAt        time.Time      `json:"createdAt"`
}

type MutationReport struct {
	Event         domain.Event            `json:"event"`
	Invalidated   []RecommendationSummary `json:"invalidated"`
	LocksAffected []LockSummary           `json:"locksAffected"`
	Unaffected    int                     `json:"unaffected"`
	Detail        map[string]string       `json:"detail,omitempty"`
}

type Difference struct {
	Field string `json:"field"`
	Label string `json:"label"`
	A     string `json:"a"`
	B     string `json:"b"`
}

type Comparison struct {
	A           *domain.Recommendation `json:"a"`
	B           *domain.Recommendation `json:"b"`
	Differences []Difference           `json:"differences"`
}

type RecommendationFilter struct {
	DatasetID   string
	DimensionID string
	GoalID      string
	Status      string
	LogicalKey  string
}
