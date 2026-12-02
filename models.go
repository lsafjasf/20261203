package main

import "time"

// Group 表示一个实验组或对照组。
type Group struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IsControl  bool   `json:"is_control"`
	SampleSize int    `json:"sample_size"`
}

// MetricResult 表示某个指标在实验组与对照组上的结果。
type MetricResult struct {
	MetricID          string  `json:"metric_id"`
	MetricName        string  `json:"metric_name"`
	Unit              string  `json:"unit"`
	ControlValue      float64 `json:"control_value"`
	TreatmentValue    float64 `json:"treatment_value"`
	PValue            float64 `json:"p_value"`
	DefinitionVersion string  `json:"definition_version"` // 指标口径版本
}

// Experiment 一次实验的完整输入：分组、随机化标记与指标结果。
type Experiment struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Randomized       bool              `json:"randomized"`
	MinSampleSize    int               `json:"min_sample_size"`
	MetricDefinition map[string]string `json:"metric_definition"` // metric_id -> 期望口径版本
	Groups           []Group           `json:"groups"`
	Metrics          []MetricResult    `json:"metrics"`
}

// Conclusion 一条结论文本。人工修改与证据一旦产生即锁定。
type Conclusion struct {
	ID             string    `json:"id"`
	ExperimentID   string    `json:"experiment_id"`
	MetricID       string    `json:"metric_id"`
	Text           string    `json:"text"`
	Confidence     string    `json:"confidence"` // high / low
	Warnings       []string  `json:"warnings"`
	Evidence       []string  `json:"evidence"`        // 锁定：回填不改写
	ManuallyEdited bool      `json:"manually_edited"` // 锁定：回填不重算
	DependsOn      []string  `json:"depends_on"`      // 依赖的数据键，用于回填定位
	Version        int       `json:"version"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// BackfillRecord 一次数据回填的审计记录。
type BackfillRecord struct {
	ID                 string    `json:"id"`
	ExperimentID       string    `json:"experiment_id"`
	ChangedMetrics     []string  `json:"changed_metrics"`
	Recomputed         []string  `json:"recomputed"`          // 被重算的结论 ID
	SkippedLocked      []string  `json:"skipped_locked"`      // 因人工修改被跳过的结论 ID
	AffectedParagraphs []string  `json:"affected_paragraphs"` // 受影响段落（结论 ID 列表）
	CreatedAt          time.Time `json:"created_at"`
}

// ValidationReport 校验服务输出：随机化、样本量、口径变化。
type ValidationReport struct {
	Randomized         bool     `json:"randomized"`
	RandomizationIssue string   `json:"randomization_issue,omitempty"`
	SampleSufficient   bool     `json:"sample_sufficient"`
	SampleIssues       []string `json:"sample_issues,omitempty"`
	DefinitionChanges  []string `json:"definition_changes,omitempty"`
}

// MockInsight 本地 mock 返回的风险说明与后续建议。
type MockInsight struct {
	Risks       []string `json:"risks"`
	Suggestions []string `json:"suggestions"`
}
