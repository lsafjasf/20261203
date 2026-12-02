package runbook

import "time"

// CheckRef 引用本地 mock 中定义的前置检查步骤。
type CheckRef struct {
	ID       string `json:"id"`
	Required bool   `json:"required"`
}

// Command 描述手册步骤要执行的命令及其权限与版本约束。
type Command struct {
	Name               string   `json:"name"`
	Args               []string `json:"args,omitempty"`
	RequiredPermission string   `json:"requiredPermission"`
	MinVersion         string   `json:"minVersion"`
	MaxVersion         string   `json:"maxVersion"` // 空表示上不封顶
}

// RollbackCheck 描述步骤回滚后的校验。
type RollbackCheck struct {
	Command string `json:"command"`
	Expect  string `json:"expect"`
}

// Step 手册步骤：前置条件 + 命令 + 回滚检查。
type Step struct {
	ID            string        `json:"id"`
	Title         string        `json:"title"`
	Preconditions []CheckRef    `json:"preconditions"`
	Command       Command       `json:"command"`
	Rollback      RollbackCheck `json:"rollback"`
}

// Runbook 一次发布使用的运行手册。
type Runbook struct {
	Service       string `json:"service"`
	TargetVersion string `json:"targetVersion"`
	Steps         []Step `json:"steps"`
	// RollbackOrder 声明回滚步骤 ID 顺序，必须为 Steps 的逆序。
	RollbackOrder []string `json:"rollbackOrder"`
}

// ServiceState 记录服务当前版本。
type ServiceState struct {
	Service string `json:"service"`
	Version string `json:"version"`
}

// InvalidStep 版本变化后被判定失效的步骤。
type InvalidStep struct {
	StepID     string    `json:"stepId"`
	Reasons    []string  `json:"reasons"`
	DetectedAt time.Time `json:"detectedAt"`
	Resolved   bool      `json:"resolved"`
}

// Replacement 人工替换失效命令的记录。
type Replacement struct {
	StepID     string    `json:"stepId"`
	OldCommand string    `json:"oldCommand"`
	NewCommand Command   `json:"newCommand"`
	Operator   string    `json:"operator"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"createdAt"`
}

// BlockState 持久化到 JSON 文件的阻断状态。
type BlockState struct {
	Blocked      bool          `json:"blocked"`
	Version      string        `json:"version"`
	InvalidSteps []InvalidStep `json:"invalidSteps"`
	Replacements []Replacement `json:"replacements"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

// ValidationReport 一次完整校验的结果。
type ValidationReport struct {
	Version          string            `json:"version"`
	PrecheckIssues   map[string]string `json:"precheckIssues"`
	PermissionIssues map[string]string `json:"permissionIssues"`
	RollbackIssues   []string          `json:"rollbackIssues"`
	InvalidSteps     []InvalidStep     `json:"invalidSteps"`
	Blocked          bool              `json:"blocked"`
}
