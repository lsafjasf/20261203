package main

import "time"

const (
	StatusDraft     = "draft"
	StatusPublished = "published"

	ImpactRecomputed = "recomputed"
	ImpactProtected  = "protected-skipped"
	ImpactNone       = ""

	JSONSourceMock = "local-mock:course-orchestrator-v1"
)

// Course 是编排页当前课程的目标、学分与课时总量约束。
type Course struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	TargetObjectiveIDs []string  `json:"targetObjectiveIds"`
	TargetCredits      float64   `json:"targetCredits"`
	TargetHours        int       `json:"targetHours"`
	Status             string    `json:"status"`
	CurrentVersionID   string    `json:"currentVersionId,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// Objective 是课程目标；章节通过 ObjectiveIDs 声明覆盖关系。
type Objective struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Priority    int       `json:"priority"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Module 是必讲模块目录；Required=true 的模块必须被章节引用。
type Module struct {
	ID           string `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	Required     bool   `json:"required"`
	DefaultHours int    `json:"defaultHours"`
	Description  string `json:"description"`
}

// ExerciseSuggestion 是本地 mock 为章节生成的练习建议。
type ExerciseSuggestion struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Kind             string `json:"kind"`
	EstimatedMinutes int    `json:"estimatedMinutes"`
	MockReason       string `json:"mockReason"`
	Source           string `json:"source"`
}

// Chapter 是课程编排的最小章节节点。
type Chapter struct {
	ID                  string               `json:"id"`
	Code                string               `json:"code"`
	Title               string               `json:"title"`
	Summary             string               `json:"summary"`
	ObjectiveIDs        []string             `json:"objectiveIds"`
	ModuleIDs           []string             `json:"moduleIds"`
	Credits             float64              `json:"credits"`
	Hours               int                  `json:"hours"`
	PrerequisiteIDs     []string             `json:"prerequisiteIds"`
	Order               int                  `json:"order"`
	Completed           bool                 `json:"completed"`
	Locked              bool                 `json:"locked"`
	Affected            bool                 `json:"affected"`
	ImpactStatus        string               `json:"impactStatus,omitempty"`
	ImpactNote          string               `json:"impactNote,omitempty"`
	MockOrder           int                  `json:"mockOrder"`
	ExerciseSuggestions []ExerciseSuggestion `json:"exerciseSuggestions"`
	RecomputedAt        *time.Time           `json:"recomputedAt,omitempty"`
	CreatedAt           time.Time            `json:"createdAt"`
	UpdatedAt           time.Time            `json:"updatedAt"`
}

// HourSnapshot 是某一编排版本下章节课时/学分的不可变快照记录。
type HourSnapshot struct {
	ID                 string    `json:"id"`
	ChapterID          string    `json:"chapterId"`
	ChapterCode        string    `json:"chapterCode"`
	ChapterTitle       string    `json:"chapterTitle"`
	Hours              int       `json:"hours"`
	Credits            float64   `json:"credits"`
	CourseTotalHours   int       `json:"courseTotalHours"`
	CourseTotalCredits float64   `json:"courseTotalCredits"`
	VersionNumber      int       `json:"versionNumber"`
	Reason             string    `json:"reason"`
	CreatedAt          time.Time `json:"createdAt"`
}

// LegacyPath 保存章节编码或路径变更前的旧路径，便于旧链接/旧导入追溯。
type LegacyPath struct {
	ID             string     `json:"id"`
	OldPath        string     `json:"oldPath"`
	NewPath        string     `json:"newPath"`
	ChapterID      string     `json:"chapterId"`
	ChapterCode    string     `json:"chapterCode"`
	Reason         string     `json:"reason"`
	CreatedAt      time.Time  `json:"createdAt"`
	LastResolvedAt *time.Time `json:"lastResolvedAt,omitempty"`
}

// CourseSnapshot 是版本回滚所需的完整编排快照，依赖关系按原值保存。
type CourseSnapshot struct {
	Course     Course      `json:"course"`
	Objectives []Objective `json:"objectives"`
	Modules    []Module    `json:"modules"`
	Chapters   []Chapter   `json:"chapters"`
}

// CourseVersion 是不可变课程版本；Rollback 可恢复其中的先修关系。
type CourseVersion struct {
	ID        string         `json:"id"`
	Number    int            `json:"number"`
	Label     string         `json:"label"`
	Reason    string         `json:"reason"`
	CreatedAt time.Time      `json:"createdAt"`
	Snapshot  CourseSnapshot `json:"snapshot"`
}

// AuditEvent 记录关键编排操作，方便页面和 JSON 文件核对。
type AuditEvent struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"createdAt"`
}

type Totals struct {
	ChapterCount  int     `json:"chapterCount"`
	CreditTotal   float64 `json:"creditTotal"`
	HoursTotal    int     `json:"hoursTotal"`
	RequiredCount int     `json:"requiredModuleCount"`
	CoveredGoals  int     `json:"coveredGoalCount"`
	TargetGoals   int     `json:"targetGoalCount"`
}

type ValidationIssue struct {
	Code      string   `json:"code"`
	Severity  string   `json:"severity"`
	Message   string   `json:"message"`
	ChapterID string   `json:"chapterId,omitempty"`
	Cycle     []string `json:"cycle,omitempty"`
}

type ValidationReport struct {
	OK     bool              `json:"ok"`
	Issues []ValidationIssue `json:"issues"`
	Cycles [][]string        `json:"cycles"`
	Totals Totals            `json:"totals"`
}

type RecomputeReport struct {
	Reason              string   `json:"reason"`
	ChangedObjectiveIDs []string `json:"changedObjectiveIds"`
	AffectedChapterIDs  []string `json:"affectedChapterIds"`
	RecomputedIDs       []string `json:"recomputedChapterIds"`
	SkippedProtectedIDs []string `json:"skippedProtectedChapterIds"`
	UnaffectedCount     int      `json:"unaffectedCount"`
}

type State struct {
	Course          Course           `json:"course"`
	Objectives      []Objective      `json:"objectives"`
	Modules         []Module         `json:"modules"`
	Chapters        []Chapter        `json:"chapters"`
	Validation      ValidationReport `json:"validation"`
	Versions        []CourseVersion  `json:"versions"`
	HourSnapshots   []HourSnapshot   `json:"hourSnapshots"`
	LegacyPaths     []LegacyPath     `json:"legacyPaths"`
	AuditEvents     []AuditEvent     `json:"auditEvents"`
	RecomputeReport *RecomputeReport `json:"recomputeReport,omitempty"`
}
