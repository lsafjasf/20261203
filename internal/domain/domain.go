package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

const (
	PermRead  = "metric:read"
	PermAdmin = "metric:admin"
)

// Source 描述某个字段值的来源（血缘/出处）。
type Source struct {
	System        string `json:"system"`
	RecordID      string `json:"recordId"`
	VersionID     string `json:"versionId"`
	EffectiveFrom string `json:"effectiveFrom"`
	Hash          string `json:"hash"`
	FetchedAt     string `json:"fetchedAt"`
}

// FieldSource 是带出处的字段值：指标问答中定义、公式、负责人、生效版本都使用它。
type FieldSource struct {
	Value  string `json:"value"`
	Source Source `json:"source"`
}

// MetricVersion 是指标的一个口径版本。
type MetricVersion struct {
	ID             string            `json:"id"`
	Definition     string            `json:"definition"`
	Formula        string            `json:"formula"`
	Owner          string            `json:"owner"`
	EffectiveFrom  string            `json:"effectiveFrom"`
	EffectiveTo    string            `json:"effectiveTo,omitempty"`
	Status         string            `json:"status"` // active | superseded | rolled-back
	Value          float64           `json:"value"`
	CalcGeneration int               `json:"calcGeneration"`
	UpdatedAt      string            `json:"updatedAt"`
	Sources        map[string]Source `json:"sources"` // definition | formula | owner | effective
}

// Metric 是租户内的指标聚合根，版本按时间顺序排列。
type Metric struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	TenantID     string           `json:"tenantId"`
	Versions     []*MetricVersion `json:"versions"`
	Dependencies []string         `json:"dependencies"` // 该指标计算依赖的其他指标 ID
}

// ActiveVersion 返回当前生效版本；快照数据与实时数据都通过它取生效版本。
func (m *Metric) ActiveVersion() *MetricVersion {
	for _, v := range m.Versions {
		if v.Status == "active" {
			return v
		}
	}
	return nil
}

// VersionView 是多版本并列展示用的只读视图。
type VersionView struct {
	VersionID     string            `json:"versionId"`
	Status        string            `json:"status"`
	EffectiveFrom string            `json:"effectiveFrom"`
	Definition    string            `json:"definition"`
	Formula       string            `json:"formula"`
	Owner         string            `json:"owner"`
	Value         float64           `json:"value"`
	Sources       map[string]Source `json:"sources"`
}

// Snapshot 是按租户 + 权限锁定的不可变数据快照。
type Snapshot struct {
	ID              string             `json:"id"`
	TenantID        string             `json:"tenantId"`
	PermissionHash  string             `json:"permissionHash"`
	CatalogRevision int                `json:"catalogRevision"`
	CreatedAt       string             `json:"createdAt"`
	Metrics         map[string]*Metric `json:"metrics"`
}

// Answer 是一次指标问答（含口径追问）的历史结果，会落盘为 JSON 文件。
type Answer struct {
	ID          string        `json:"id"`
	TenantID    string        `json:"tenantId"`
	UserID      string        `json:"userId"`
	SnapshotID  string        `json:"snapshotId"`
	MetricID    string        `json:"metricId"`
	Kind        string        `json:"kind"` // ask | caliber
	Definition  FieldSource   `json:"definition"`
	Formula     FieldSource   `json:"formula"`
	Owner       FieldSource   `json:"owner"`
	Effective   FieldSource   `json:"effectiveVersion"`
	SideBySide  []VersionView `json:"sideBySide,omitempty"`
	Explanation string        `json:"explanation,omitempty"`
	CreatedAt   string        `json:"createdAt"`
	Stale       bool          `json:"stale"`
	StaleReason string        `json:"staleReason,omitempty"`
}

// User 是登录主体；租户由服务端根据令牌确定，不信任客户端传入的租户。
type User struct {
	ID          string
	Name        string
	TenantID    string
	Permissions []string
}

// PermissionHash 对权限集合做稳定哈希，作为快照锁定范围的一部分。
func PermissionHash(perms []string) string {
	copied := append([]string(nil), perms...)
	sort.Strings(copied)
	sum := sha256.Sum256([]byte(strings.Join(copied, "|")))
	return hex.EncodeToString(sum[:])[:16]
}

// ContentHash 对字段内容做短哈希，用于来源记录防篡改校验。
func ContentHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:12]
}
