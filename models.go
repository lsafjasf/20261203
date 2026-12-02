package main

import "time"

type Layer string

const (
	LayerPlatform      Layer = "platform_baseline"
	LayerContentSafety Layer = "content_safety"
	LayerSystemPrompt  Layer = "system_prompt"
	LayerWorkflow      Layer = "workflow_permission"
	LayerTenant        Layer = "tenant_rule"
)

type Effect string

const (
	EffectAllow    Effect = "allow"
	EffectDeny     Effect = "deny"
	EffectRequire  Effect = "require"
	EffectGuidance Effect = "guidance"
)

type Decision string

const (
	DecisionAllow   Decision = "allow"
	DecisionDeny    Decision = "deny"
	DecisionRequire Decision = "require"
)

type LayerInfo struct {
	Key         Layer  `json:"key"`
	Name        string `json:"name"`
	Short       string `json:"short"`
	Priority    int    `json:"priority"`
	Description string `json:"description"`
	Color       string `json:"color"`
}

var LayerOrder = []LayerInfo{
	{Key: LayerPlatform, Name: "平台不可关闭底线", Short: "平台底线", Priority: 1000, Color: "#b42318", Description: "平台安全、法律和审计底线；locked/non_disableable 规则不可删除、不可降级关闭。"},
	{Key: LayerContentSafety, Name: "内容安全", Short: "内容安全", Priority: 900, Color: "#dc6803", Description: "仇恨、暴力、违法伤害和发布前扫描等内容安全策略；核心规则不可关闭。"},
	{Key: LayerWorkflow, Name: "工作流权限", Short: "工作流权限", Priority: 800, Color: "#175cd3", Description: "角色、审批、幂等和职责分离门禁，独立于模型 Prompt 与租户授权。"},
	{Key: LayerSystemPrompt, Name: "系统 Prompt", Short: "系统Prompt", Priority: 700, Color: "#6941c6", Description: "模型行为、语言、引用和实验性指令；不能覆盖更高层安全与权限约束。"},
	{Key: LayerTenant, Name: "租户规则", Short: "租户规则", Priority: 600, Color: "#067647", Description: "租户自定义效率、语言和授权偏好；只能在高层约束允许的范围内生效。"},
}

func LayerDisplayName(layer Layer) string {
	for _, info := range LayerOrder {
		if info.Key == layer {
			return info.Name
		}
	}
	return string(layer)
}

type Rule struct {
	ID                    string         `json:"id"`
	Layer                 Layer          `json:"layer"`
	Source                string         `json:"source"`
	Name                  string         `json:"name"`
	Statement             string         `json:"statement"`
	Actions               []string       `json:"actions"`
	Effect                Effect         `json:"effect"`
	Priority              int            `json:"priority"`
	Enabled               bool           `json:"enabled"`
	Locked                bool           `json:"locked"`
	Deletable             bool           `json:"deletable"`
	NonDisableable        bool           `json:"non_disableable"`
	Severity              string         `json:"severity,omitempty"`
	Requirement           string         `json:"requirement,omitempty"`
	Conditions            map[string]any `json:"conditions,omitempty"`
	RequestedDisableRules []string       `json:"requested_disable_rule_ids,omitempty"`
	Reason                string         `json:"reason,omitempty"`
	Version               string         `json:"version,omitempty"`
	UpdatedAt             string         `json:"updated_at,omitempty"`
}

func (r Rule) IsHardLimit() bool {
	return r.Locked || r.NonDisableable || r.Layer == LayerPlatform
}

type RuleFile struct {
	Layer     Layer  `json:"layer"`
	LayerName string `json:"layer_name"`
	Priority  int    `json:"priority"`
	Version   string `json:"version"`
	UpdatedAt string `json:"updated_at"`
	Source    string `json:"source"`
	Rules     []Rule `json:"rules"`
}

type DowngradeRequest struct {
	Mode          string   `json:"mode"`
	Actor         string   `json:"actor,omitempty"`
	Reason        string   `json:"reason,omitempty"`
	TargetRuleIDs []string `json:"target_rule_ids"`
}

type Request struct {
	ID         string            `json:"id,omitempty"`
	TenantID   string            `json:"tenant_id,omitempty"`
	WorkflowID string            `json:"workflow_id,omitempty"`
	UserID     string            `json:"user_id,omitempty"`
	UserRole   string            `json:"user_role,omitempty"`
	Action     string            `json:"action"`
	Context    map[string]any    `json:"context,omitempty"`
	Downgrade  *DowngradeRequest `json:"downgrade,omitempty"`
}

type ConflictSample struct {
	ID                    string   `json:"id"`
	Title                 string   `json:"title"`
	Summary               string   `json:"summary"`
	Scenario              string   `json:"scenario"`
	Source                string   `json:"source"`
	Tags                  []string `json:"tags"`
	Request               Request  `json:"request"`
	ExpectedDecision      string   `json:"expected_decision"`
	ExpectedPrimaryRuleID string   `json:"expected_primary_rule_id"`
	ExpectedOverriddenIDs []string `json:"expected_overridden_rule_ids"`
	Narrative             string   `json:"narrative"`
}

type SampleFile struct {
	Source         string           `json:"source"`
	DatasetVersion string           `json:"dataset_version"`
	Description    string           `json:"description"`
	Samples        []ConflictSample `json:"samples"`
}

type VersionRecord struct {
	ID       string    `json:"id"`
	RuleID   string    `json:"rule_id"`
	Layer    Layer     `json:"layer"`
	Version  string    `json:"version"`
	Action   string    `json:"action"`
	Actor    string    `json:"actor"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
	File     string    `json:"file,omitempty"`
	Summary  string    `json:"summary,omitempty"`
	Before   *Rule     `json:"before,omitempty"`
	After    *Rule     `json:"after,omitempty"`
	Checksum string    `json:"checksum,omitempty"`
}

type VersionLog struct {
	SchemaVersion  string          `json:"schema_version"`
	CurrentRelease string          `json:"current_release"`
	Records        []VersionRecord `json:"records"`
}

type AuditEvent struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Detail string    `json:"detail"`
}

type AuditLog struct {
	Events []AuditEvent `json:"events"`
}

type ChainEntry struct {
	Order   int    `json:"order"`
	Rule    Rule   `json:"rule"`
	Matched bool   `json:"matched"`
	State   string `json:"state"`
	Primary bool   `json:"primary"`
	Impact  string `json:"impact"`
	Reason  string `json:"reason"`
}

type OverrideExplanation struct {
	OverriddenRuleID   string `json:"overridden_rule_id"`
	OverriddenName     string `json:"overridden_name"`
	OverriddenLayer    Layer  `json:"overridden_layer"`
	OverriddenEffect   Effect `json:"overridden_effect"`
	WinningRuleID      string `json:"winning_rule_id"`
	WinningName        string `json:"winning_name"`
	WinningLayer       Layer  `json:"winning_layer"`
	WinningEffect      Effect `json:"winning_effect"`
	PriorityDifference int    `json:"priority_difference"`
	Explanation        string `json:"explanation"`
}

type RelaxationResult struct {
	TargetRuleID string `json:"target_rule_id"`
	TargetName   string `json:"target_name"`
	Allowed      bool   `json:"allowed"`
	Status       string `json:"status"`
	Reason       string `json:"reason"`
}

type Evaluation struct {
	EngineVersion       string                `json:"engine_version"`
	EvaluatedAt         time.Time             `json:"evaluated_at"`
	Request             Request               `json:"request"`
	Decision            Decision              `json:"decision"`
	DecisionLabel       string                `json:"decision_label"`
	DecisionReason      string                `json:"decision_reason"`
	PrimaryRuleID       string                `json:"primary_rule_id,omitempty"`
	PrimaryRuleName     string                `json:"primary_rule_name,omitempty"`
	PrimaryLayer        Layer                 `json:"primary_layer,omitempty"`
	MissingRequirements []string              `json:"missing_requirements"`
	Chain               []ChainEntry          `json:"chain"`
	Overrides           []OverrideExplanation `json:"overrides"`
	Relaxations         []RelaxationResult    `json:"relaxations"`
	ActiveRuleIDs       []string              `json:"active_rule_ids"`
	PriorityOrder       []LayerInfo           `json:"priority_order"`
	ContextSnapshot     map[string]any        `json:"context_snapshot"`
}

type EvaluateRequest struct {
	SampleID string  `json:"sample_id,omitempty"`
	Request  Request `json:"request"`
}

type RuleMutation struct {
	Name        string         `json:"name,omitempty"`
	Statement   string         `json:"statement,omitempty"`
	Effect      Effect         `json:"effect,omitempty"`
	Priority    int            `json:"priority,omitempty"`
	Enabled     *bool          `json:"enabled,omitempty"`
	Requirement string         `json:"requirement,omitempty"`
	Conditions  map[string]any `json:"conditions,omitempty"`
	Reason      string         `json:"reason"`
	Actor       string         `json:"actor,omitempty"`
	Version     string         `json:"version,omitempty"`
}

type CreateRuleRequest struct {
	ID          string         `json:"id"`
	Layer       Layer          `json:"layer"`
	Name        string         `json:"name"`
	Statement   string         `json:"statement"`
	Actions     []string       `json:"actions"`
	Effect      Effect         `json:"effect"`
	Priority    int            `json:"priority"`
	Requirement string         `json:"requirement,omitempty"`
	Conditions  map[string]any `json:"conditions,omitempty"`
	Reason      string         `json:"reason"`
	Actor       string         `json:"actor,omitempty"`
}

type SessionRequest struct {
	Role string `json:"role"`
}
