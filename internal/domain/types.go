// Package domain 定义资料推荐服务的领域模型。
// 推荐同时受任务目标、权限、资源版本与项目状态四类约束。
package domain

import "time"

// ResourceType 资料候选类型。
type ResourceType string

const (
	TypeArticle  ResourceType = "article"
	TypeTemplate ResourceType = "template"
	TypeContact  ResourceType = "contact"
)

// ResourceStatus 资源生命周期状态，失效资源由服务端过滤。
type ResourceStatus string

const (
	StatusActive   ResourceStatus = "active"
	StatusArchived ResourceStatus = "archived"
	StatusDeleted  ResourceStatus = "deleted"
)

// ProjectStatus 项目状态，归档/暂停的项目只接受少量候选。
type ProjectStatus string

const (
	ProjectActive   ProjectStatus = "active"
	ProjectPaused   ProjectStatus = "paused"
	ProjectArchived ProjectStatus = "archived"
)

// Resource 是一份资料候选，由本地 mock 或新增接口写入。
type Resource struct {
	ID          string         `json:"id"`
	Type        ResourceType   `json:"type"`
	Title       string         `json:"title"`
	Summary     string         `json:"summary"`
	Version     string         `json:"version"`
	MinVersion  string         `json:"minVersion"`
	Status      ResourceStatus `json:"status"`
	Goals       []string       `json:"goals"`
	Permissions []string       `json:"permissions"`
	Score       int            `json:"score"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

// Project 是阅读清单所属项目，携带状态、目标与上下文版本。
type Project struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Status         ProjectStatus `json:"status"`
	Goals          []string      `json:"goals"`
	ContextVersion string        `json:"contextVersion"`
	// Roles 是角色 -> 已授予权限的映射，权限撤销后该权限被移除。
	Roles map[string][]string `json:"roles"`
}

// EvidenceSnapshot 是推荐依据快照，在推荐生成/重算时冻结，之后不随资源变化改写。
type EvidenceSnapshot struct {
	ResourceVersion string    `json:"resourceVersion"`
	ResourceStatus  string    `json:"resourceStatus"`
	ContextVersion  string    `json:"contextVersion"`
	ProjectStatus   string    `json:"projectStatus"`
	MatchedGoals    []string  `json:"matchedGoals"`
	MatchedPerms    []string  `json:"matchedPermissions"`
	Reasons         []string  `json:"reasons"`
	Score           int       `json:"score"`
	FrozenAt        time.Time `json:"frozenAt"`
}

// Recommendation 是阅读清单中的一条推荐。
type Recommendation struct {
	ID        string   `json:"id"`
	ProjectID string   `json:"projectId"`
	Resource  Resource `json:"resource"`
	Pinned    bool     `json:"pinned"`
	Dismissed bool     `json:"dismissed"`
	// DismissReason 记录忽略理由，与依据快照一起持久化到 JSON 文件。
	DismissReason string     `json:"dismissReason,omitempty"`
	DismissedAt   *time.Time `json:"dismissedAt,omitempty"`
	Active        bool       `json:"active"`
	// RemovedReason 是自动撤下时的约束说明（如权限撤销、项目切换）。
	RemovedReason string           `json:"removedReason,omitempty"`
	Evidence      EvidenceSnapshot `json:"evidence"`
	UpdatedAt     time.Time        `json:"updatedAt"`
}

// ChangeRecord 记录一次增量重算中被影响的条目，证明未受影响项不重算。
type ChangeRecord struct {
	At          time.Time `json:"at"`
	Trigger     string    `json:"trigger"`
	Scope       string    `json:"scope"`
	ProjectID   string    `json:"projectId,omitempty"`
	ResourceID  string    `json:"resourceId,omitempty"`
	Added       []string  `json:"added,omitempty"`
	Recomputed  []string  `json:"recomputed,omitempty"`
	Withdrawn   []string  `json:"withdrawn,omitempty"`
	Kept        []string  `json:"kept,omitempty"`
	Description string    `json:"description"`
}

// State 是写入 JSON 文件的完整状态集合。
type State struct {
	Resources       []Resource       `json:"resources"`
	Projects        []Project        `json:"projects"`
	Recommendations []Recommendation `json:"recommendations"`
	Changes         []ChangeRecord   `json:"changes,omitempty"`
	GeneratedAt     time.Time        `json:"generatedAt"`
}
