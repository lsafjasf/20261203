package ledger

// 本文件定义依赖清单与许可证治理服务的领域模型。
// 所有持久化文件均为 JSON，且仅使用 Go 1.24 标准库。

// 合规状态枚举。缺失许可证一律为 unknown，绝不允许判定为 pass。
const (
	StatusPass    = "pass"    // 通过：许可证已知且无异常/未决风险
	StatusUnknown = "unknown" // 未知：缺少许可证信息
	StatusRisk    = "risk"    // 风险：许可证异常或存在未修复历史风险
)

// 依赖与应用之间的关系类型。同一个依赖在不同应用中可能是 direct，也可能是 transitive。
const (
	RelationDirect     = "direct"     // 直接依赖
	RelationTransitive = "transitive" // 传递依赖
)

// 说明来源。manual 表示人工维护，批量导入/批量操作不得覆盖。
const (
	NoteSourceManual = "manual"
	NoteSourceImport = "import"
)

// License 描述一个许可证及其版本（如 Apache-2.0 的 2.0、GPL-3.0 的 3.0）。
type License struct {
	SPDX    string `json:"spdx"`    // SPDX 标识，如 MIT / Apache-2.0 / GPL-3.0；缺失时为空
	Name    string `json:"name"`    // 许可证全称
	Version string `json:"version"` // 许可证版本，如 2.0 / 3.0；MIT 等无版本许可证为 1.0
}

// App 是被映射的应用（服务/工具）。
type App struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Owner        string   `json:"owner"`
	Language     string   `json:"language"`     // 如 go
	Distribution string   `json:"distribution"` // commercial | internal | opensource
	DirectDeps   []string `json:"directDeps"`   // 直接依赖名称（Dependency.Name）
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
	ComputedAt   string   `json:"computedAt"` // 最近一次重算该应用报告的时间
}

// Dependency 是依赖目录中的一个依赖（按名称标识，带当前版本）。
type Dependency struct {
	Name      string   `json:"name"`     // 模块/包路径，如 github.com/acme/httpkit
	Version   string   `json:"version"`  // 当前版本，如 v1.8.2
	KindHint  string   `json:"kindHint"` // 导入时的来源提示（可选）
	License   *License `json:"license"`  // 许可证；nil 或 SPDX 为空表示缺失
	Homepage  string   `json:"homepage"`
	UpdatedAt string   `json:"updatedAt"`
}

// Edge 表示依赖图中的一条 requires 边。
type Edge struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Version string `json:"version,omitempty"`
}

// Mapping 是“应用 × 依赖”的映射记录，即导入后由服务建立的应用映射。
type Mapping struct {
	AppID      string   `json:"appId"`
	DepName    string   `json:"depName"`
	Relation   string   `json:"relation"` // direct | transitive
	Path       []string `json:"path"`     // 从应用直接依赖到该依赖的名称链；直接依赖为 [depName]
	Depth      int      `json:"depth"`    // 0 = 直接依赖，>=1 = 传递深度
	ComputedAt string   `json:"computedAt"`
}

// LicenseSnapshot 是某次导入/升级时冻结的许可证快照，写入 license_snapshots.json。
type LicenseSnapshot struct {
	ID             string   `json:"id"`
	DepName        string   `json:"depName"`
	DepVersion     string   `json:"depVersion"`
	License        *License `json:"license"`
	LicenseTextSHA string   `json:"licenseTextSha256,omitempty"`
	Source         string   `json:"source"` // import | seed | upgrade:<version> | mock
	CapturedAt     string   `json:"capturedAt"`
}

// UsageNote 是用途说明。key = AppID + "/" + DepName，支持按应用上下文维护。
type UsageNote struct {
	Key       string `json:"key"`
	AppID     string `json:"appId"`
	DepName   string `json:"depName"`
	Text      string `json:"text"`
	Source    string `json:"source"` // manual | import
	UpdatedBy string `json:"updatedBy,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

// HistoricalRisk 是写入 historical_risks.json 的历史风险记录（CVE/许可证风险）。
type HistoricalRisk struct {
	ID           string `json:"id"`
	DepName      string `json:"depName"`
	Severity     string `json:"severity"` // high | medium | low
	Type         string `json:"type"`     // cve | license | supply-chain
	Title        string `json:"title"`
	Description  string `json:"description"`
	AffectedUpTo string `json:"affectedUpTo,omitempty"` // 受影响版本上界（含）
	FixedIn      string `json:"fixedIn,omitempty"`      // 修复版本
	Status       string `json:"status"`                 // open | resolved
	Source       string `json:"source"`                 // 如 local-mock
	DiscoveredAt string `json:"discoveredAt"`
	ResolvedAt   string `json:"resolvedAt,omitempty"`
}

// LicenseAnomaly 是本地 mock 提供的许可证异常规则/命中结果。
type LicenseAnomaly struct {
	Code          string   `json:"code"`
	Title         string   `json:"title"`
	Severity      string   `json:"severity"` // high | medium | low
	Rule          string   `json:"rule"`
	Distributions []string `json:"distributions,omitempty"` // 命中的应用分发形态；空表示全部
	DepName       string   `json:"depName,omitempty"`
	AppID         string   `json:"appId,omitempty"`
	LicenseSPDX   string   `json:"licenseSpdx,omitempty"`
	Detail        string   `json:"detail"`
	Advice        string   `json:"advice"`
}

// Suggestion 是本地 mock 提供的兼容/升级建议。
type Suggestion struct {
	Code   string `json:"code"`
	Level  string `json:"level"` // info | warning | critical
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Action string `json:"action,omitempty"`
}

// UpgradeOption 是 mock 提供的可升级目标版本及其许可证与兼容建议。
type UpgradeOption struct {
	Version     string       `json:"version"`
	License     *License     `json:"license"`
	ReleasedAt  string       `json:"releasedAt"`
	Notes       string       `json:"notes"`
	Suggestions []Suggestion `json:"suggestions"`
}

// UpgradeEvent 记录一次依赖升级及其影响面（只重算受影响应用）。
type UpgradeEvent struct {
	ID                string            `json:"id"`
	Kind              string            `json:"kind"` // upgrade | import
	DepName           string            `json:"depName,omitempty"`
	FromVersion       string            `json:"fromVersion,omitempty"`
	ToVersion         string            `json:"toVersion,omitempty"`
	At                string            `json:"at"`
	Source            string            `json:"source"`
	AffectedAppIDs    []string          `json:"affectedAppIds"`
	RecomputedAppIDs  []string          `json:"recomputedAppIds"`
	UntouchedAppIDs   []string          `json:"untouchedAppIds"`
	ProtectedNoteKeys []string          `json:"protectedNoteKeys,omitempty"`
	BeforeStatus      map[string]string `json:"beforeStatus,omitempty"`
	AfterStatus       map[string]string `json:"afterStatus,omitempty"`
	Suggestions       []Suggestion      `json:"suggestions,omitempty"`
	Summary           string            `json:"summary"`
}

// AppReport 是一个应用最近一次重算的结果快照。
type AppReport struct {
	AppID      string       `json:"appId"`
	ComputedAt string       `json:"computedAt"`
	Status     string       `json:"status"` // 聚合状态：risk > unknown > pass
	Counts     StatusCounts `json:"counts"`
	Rows       []RowResult  `json:"rows"`
}

// StatusCounts 统计三种状态的行数。
type StatusCounts struct {
	Pass       int `json:"pass"`
	Unknown    int `json:"unknown"`
	Risk       int `json:"risk"`
	Direct     int `json:"direct"`
	Transitive int `json:"transitive"`
}

// RowResult 是清单中一行（应用 × 依赖）的重算结论。
type RowResult struct {
	AppID    string   `json:"appId"`
	DepName  string   `json:"depName"`
	Relation string   `json:"relation"`
	Path     []string `json:"path"`
	Depth    int      `json:"depth"`
	Status   string   `json:"status"`
	Reasons  []string `json:"reasons"`
}

// Manifest 是导入接口接受的清单格式（也对应 data/seed/manifest.json）。
type Manifest struct {
	ManifestVersion string            `json:"manifestVersion"`
	Source          string            `json:"source"`
	ImportedAt      string            `json:"importedAt,omitempty"`
	Apps            []ManifestApp     `json:"apps"`
	Libraries       []ManifestLibrary `json:"libraries"`
	ManualNotes     []ManifestNote    `json:"manualNotes,omitempty"`
	Risks           []HistoricalRisk  `json:"risks,omitempty"`
}

// ManifestNote 是清单中携带的人工用途说明（首次导入落为 manual，之后受批量保护）。
type ManifestNote struct {
	AppID     string `json:"appId"`
	DepName   string `json:"depName"`
	Text      string `json:"text"`
	UpdatedBy string `json:"updatedBy,omitempty"`
}

// ManifestApp 是清单中的应用及其直接依赖。
type ManifestApp struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Owner        string           `json:"owner"`
	Language     string           `json:"language"`
	Distribution string           `json:"distribution"`
	Direct       []ManifestDepRef `json:"direct"`
}

// ManifestDepRef 是清单中对一个依赖的引用，可附带版本、许可证与用途说明。
type ManifestDepRef struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	License *License `json:"license,omitempty"`
	Usage   string   `json:"usage,omitempty"`
}

// ManifestLibrary 是传递依赖图中的库节点及其 requires 边。
type ManifestLibrary struct {
	Name     string           `json:"name"`
	Version  string           `json:"version"`
	License  *License         `json:"license,omitempty"`
	Homepage string           `json:"homepage,omitempty"`
	Requires []ManifestDepRef `json:"requires,omitempty"`
}
