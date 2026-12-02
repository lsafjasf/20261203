package domain

// Sample 是评测集中的一条样本，来源、版本与去重键在导入时固化。
type Sample struct {
	ID             string   `json:"id"`
	Content        string   `json:"content"`
	Tags           []string `json:"tags"`
	DedupKey       string   `json:"dedup_key"`
	SourceBatchID  string   `json:"source_batch_id"`
	SourceName     string   `json:"source_name"`
	SourceVersion  string   `json:"source_version"`
	CreatedAt      string   `json:"created_at"`
	Status         string   `json:"status"` // active | withdrawn
	WithdrawReason string   `json:"withdraw_reason,omitempty"`
	WithdrawnAt    string   `json:"withdrawn_at,omitempty"`
}

// ImportItem 是导入请求中的单条候选样本。
type ImportItem struct {
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
}

// RejectedItem 记录未进入评测集的候选样本及原因。
type RejectedItem struct {
	Content string `json:"content"`
	Reason  string `json:"reason"` // invalid | privacy | polluted | duplicate
	Detail  string `json:"detail"`
}

// ImportBatch 记录一次导入的来源、版本、采纳与拦截明细。
type ImportBatch struct {
	ID             string         `json:"id"`
	Source         string         `json:"source"`
	Version        string         `json:"version"`
	ImportedAt     string         `json:"imported_at"`
	ImportedIDs    []string       `json:"imported_sample_ids"`
	Rejected       []RejectedItem `json:"rejected"`
	SnapshotID     string         `json:"snapshot_id,omitempty"`
	CoverageBefore float64        `json:"coverage_before"`
	CoverageAfter  float64        `json:"coverage_after"`
}

// Snapshot 是一次锁定的评测快照，父子关系构成版本链，锁定后不可变。
type Snapshot struct {
	ID              string         `json:"id"`
	ParentID        string         `json:"parent_id,omitempty"`
	Reason          string         `json:"reason"` // seed | import | withdraw
	RefID           string         `json:"ref_id,omitempty"`
	CreatedAt       string         `json:"created_at"`
	Locked          bool           `json:"locked"`
	SampleIDs       []string       `json:"sample_ids"`
	TagCounts       map[string]int `json:"tag_counts"`
	CoveredTagCount int            `json:"covered_tag_count"`
	TotalTagCount   int            `json:"total_tag_count"`
	CoveragePercent float64        `json:"coverage_percent"`
	PrevPercent     float64        `json:"prev_percent"`
}

// Withdrawal 记录样本撤回，以及历史上包含该样本的相关快照。
type Withdrawal struct {
	ID                  string   `json:"id"`
	SampleID            string   `json:"sample_id"`
	Reason              string   `json:"reason"`
	CreatedAt           string   `json:"created_at"`
	AffectedSnapshotIDs []string `json:"affected_snapshot_ids"`
	NewSnapshotID       string   `json:"new_snapshot_id"`
}

// CorpusEntry 是训练/线上问题语料中的一条，用于训练污染比对。
type CorpusEntry struct {
	ID      string `json:"id"`
	Source  string `json:"source"` // training | online
	Content string `json:"content"`
}

// Suggestion 是本地 mock 给出的新样本建议。
type Suggestion struct {
	Tag     string `json:"tag"`
	Content string `json:"content"`
	Reason  string `json:"reason"`
}

// TagCoverage 描述单个需求标签的覆盖情况。
type TagCoverage struct {
	Tag     string `json:"tag"`
	Count   int    `json:"count"`
	Covered bool   `json:"covered"`
}

// CoverageView 是覆盖率页面与接口使用的视图。
type CoverageView struct {
	TagCounts       map[string]int `json:"tag_counts"`
	Tags            []TagCoverage  `json:"tags"`
	CoveredTagCount int            `json:"covered_tag_count"`
	TotalTagCount   int            `json:"total_tag_count"`
	CoveragePercent float64        `json:"coverage_percent"`
	ActiveSamples   int            `json:"active_samples"`
}
