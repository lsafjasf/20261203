package rules

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

const (
	StatusDraft   = "draft"
	StatusStaged  = "staged"
	StatusEnabled = "enabled"
)

type Rule struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Priority    int     `json:"priority"`
	Trigger     Trigger `json:"trigger"`
	Action      Action  `json:"action"`
	Version     int     `json:"version"`
	CreatedAt   string  `json:"createdAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

type Trigger struct {
	Event      string      `json:"event"`
	EventLabel string      `json:"eventLabel"`
	Conditions []Condition `json:"conditions"`
}

type Condition struct {
	Field    string `json:"field"`
	Label    string `json:"label"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
	Unit     string `json:"unit,omitempty"`
}

type Action struct {
	Type   string `json:"type"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

type Issue struct {
	Severity   string `json:"severity"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion"`
}

type Conflict struct {
	Severity       string `json:"severity"`
	Code           string `json:"code"`
	ExistingRuleID string `json:"existingRuleId"`
	ExistingName   string `json:"existingName"`
	Message        string `json:"message"`
	Suggestion     string `json:"suggestion"`
}

type Analysis struct {
	CanEnable   bool       `json:"canEnable"`
	Conflicts   []Conflict `json:"conflicts"`
	Ambiguities []Issue    `json:"ambiguities"`
	Summary     string     `json:"summary"`
}

type ParseResult struct {
	Rule        Rule     `json:"rule"`
	Ambiguities []Issue  `json:"ambiguities"`
	Confidence  float64  `json:"confidence"`
	Steps       []string `json:"steps"`
}

type Event struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Type        string         `json:"type"`
	Fields      map[string]any `json:"fields"`
	Tags        []string       `json:"tags,omitempty"`
}

type CandidateHit struct {
	RuleID      string `json:"ruleId"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Priority    int    `json:"priority"`
	UpdatedAt   string `json:"updatedAt"`
	Action      Action `json:"action"`
	Matched     bool   `json:"matched"`
	Reason      string `json:"reason"`
	Selected    bool   `json:"selected"`
	IsCandidate bool   `json:"isCandidate"`
}

type PreviewResult struct {
	EventID             string         `json:"eventId"`
	EventName           string         `json:"eventName"`
	EventType           string         `json:"eventType"`
	Matched             bool           `json:"matched"`
	WinningRuleID       string         `json:"winningRuleId,omitempty"`
	WinningAction       *Action        `json:"winningAction,omitempty"`
	Hits                []CandidateHit `json:"hits"`
	PriorityExplanation string         `json:"priorityExplanation"`
}

type PreviewResponse struct {
	Source       string          `json:"source"`
	Matches      []PreviewResult `json:"matches"`
	MatchedCount int             `json:"matchedCount"`
	Summary      string          `json:"summary"`
}

type VersionRecord struct {
	ID        string `json:"id"`
	RuleID    string `json:"ruleId"`
	Version   int    `json:"version"`
	EnabledAt string `json:"enabledAt"`
	Rule      Rule   `json:"rule"`
}

type HitRecord struct {
	ID             string   `json:"id"`
	At             string   `json:"at"`
	RuleID         string   `json:"ruleId"`
	RuleVersion    int      `json:"ruleVersion"`
	EventID        string   `json:"eventId"`
	EventType      string   `json:"eventType"`
	MatchedRuleIDs []string `json:"matchedRuleIds"`
	WinningRuleID  string   `json:"winningRuleId,omitempty"`
	Priority       int      `json:"priority"`
}

func NewID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return prefix + "-" + time.Now().UTC().Format("150405.000")
	}
	return prefix + "-" + hex.EncodeToString(b)
}

func Now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func DeriveName(text string, eventLabel string) string {
	text = strings.TrimSpace(strings.Trim(text, "。！？!?.;；"))
	const limit = 26
	runes := []rune(text)
	if len(runes) > limit {
		text = string(runes[:limit]) + "…"
	}
	if text == "" && eventLabel != "" {
		return eventLabel + "自动化"
	}
	if text == "" {
		return "未命名规则"
	}
	return text
}
