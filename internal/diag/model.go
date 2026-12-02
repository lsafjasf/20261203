package diag

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const SchemaVersion = 1
const AlignmentEngine = "go1.24-stdlib"

type Environment struct {
	ID             string `json:"id"`
	OS             string `json:"os"`
	Arch           string `json:"arch"`
	GoVersion      string `json:"goVersion"`
	ServiceVersion string `json:"serviceVersion"`
	Host           string `json:"host"`
}

func (e Environment) Key() string {
	return strings.Join([]string{e.ID, e.OS, e.Arch, e.GoVersion, e.ServiceVersion, e.Host}, "\x1f")
}

func (e Environment) HasDetails() bool {
	return strings.TrimSpace(e.ID) != "" ||
		strings.TrimSpace(e.OS) != "" ||
		strings.TrimSpace(e.Arch) != "" ||
		strings.TrimSpace(e.GoVersion) != "" ||
		strings.TrimSpace(e.ServiceVersion) != "" ||
		strings.TrimSpace(e.Host) != ""
}

func (e Environment) Label() string {
	parts := make([]string, 0, 3)
	for _, value := range []string{e.ID, e.OS, e.Arch, e.GoVersion, e.Host} {
		if strings.TrimSpace(value) != "" {
			parts = append(parts, value)
		}
	}
	if len(parts) == 0 {
		return "未命名环境"
	}
	return strings.Join(parts, " / ")
}

type CodeVersion struct {
	Revision   string    `json:"revision"`
	Branch     string    `json:"branch"`
	Dirty      bool      `json:"dirty"`
	CapturedAt time.Time `json:"capturedAt"`
}

func (c CodeVersion) Key() string {
	state := "clean"
	if c.Dirty {
		state = "dirty"
	}
	return c.Revision + "\x1f" + c.Branch + "\x1f" + state
}

func (c CodeVersion) ShortRevision() string {
	revision := strings.TrimSpace(c.Revision)
	if len(revision) > 12 {
		return revision[:12]
	}
	if revision == "" {
		return "dev"
	}
	return revision
}

type SnippetLine struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
	Focus  bool   `json:"focus"`
}

type Snippet struct {
	Path      string        `json:"path"`
	StartLine int           `json:"startLine"`
	EndLine   int           `json:"endLine"`
	FocusLine int           `json:"focusLine"`
	Lines     []SnippetLine `json:"lines"`
}

type AlignedFrame struct {
	Function       string   `json:"function"`
	File           string   `json:"file"`
	RelativeFile   string   `json:"relativeFile,omitempty"`
	Line           int      `json:"line"`
	Column         int      `json:"column,omitempty"`
	Snippet        *Snippet `json:"snippet,omitempty"`
	AlignmentError string   `json:"alignmentError,omitempty"`
}

type Alignment struct {
	Engine     string    `json:"engine"`
	SourceRoot string    `json:"sourceRoot"`
	AlignedAt  time.Time `json:"alignedAt"`
}

type Occurrence struct {
	ID          string         `json:"id"`
	Message     string         `json:"message"`
	ErrorType   string         `json:"errorType"`
	StackTrace  string         `json:"stackTrace"`
	Frames      []AlignedFrame `json:"frames"`
	Environment Environment    `json:"environment"`
	Code        CodeVersion    `json:"code"`
	Alignment   Alignment      `json:"alignment"`
	CapturedAt  time.Time      `json:"capturedAt"`
}

type FieldChange struct {
	Field string `json:"field"`
	Base  string `json:"base"`
	Retry string `json:"retry"`
}

type RetryDiff struct {
	BaseAttemptID      string        `json:"baseAttemptId,omitempty"`
	BaseOutcome        string        `json:"baseOutcome,omitempty"`
	Outcome            string        `json:"outcome"`
	OutcomeChanged     bool          `json:"outcomeChanged"`
	CodeChanged        bool          `json:"codeChanged"`
	EnvironmentChanges []FieldChange `json:"environmentChanges"`
	Summary            string        `json:"summary"`
}

type Attempt struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Step        string      `json:"step"`
	Outcome     string      `json:"outcome"`
	ErrorText   string      `json:"errorText,omitempty"`
	DurationMS  int64       `json:"durationMs"`
	StartedAt   time.Time   `json:"startedAt"`
	Environment Environment `json:"environment"`
	Code        CodeVersion `json:"code"`
	RetryOf     string      `json:"retryOf,omitempty"`
	RetryDiff   *RetryDiff  `json:"retryDiff,omitempty"`
	EvidenceIDs []string    `json:"evidenceIds"`
}

type Evidence struct {
	ID          string      `json:"id"`
	AttemptID   string      `json:"attemptId,omitempty"`
	Kind        string      `json:"kind"`
	Summary     string      `json:"summary"`
	Content     string      `json:"content"`
	Environment Environment `json:"environment"`
	Code        CodeVersion `json:"code"`
	CapturedAt  time.Time   `json:"capturedAt"`
}

type RepairEvent struct {
	Status    string    `json:"status"`
	Summary   string    `json:"summary"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Repair struct {
	Status    string        `json:"status"`
	Summary   string        `json:"summary"`
	UpdatedAt time.Time     `json:"updatedAt"`
	History   []RepairEvent `json:"history"`
}

type Assertion struct {
	ID            string   `json:"id"`
	Cause         string   `json:"cause"`
	Confidence    float64  `json:"confidence"`
	Reason        string   `json:"reason"`
	SuggestionIDs []string `json:"suggestionIds"`
}

type Suggestion struct {
	ID        string `json:"id"`
	Priority  string `json:"priority"`
	Action    string `json:"action"`
	Rationale string `json:"rationale"`
}

type Analysis struct {
	Classification string       `json:"classification"`
	Summary        string       `json:"summary"`
	Reason         string       `json:"reason"`
	Assertions     []Assertion  `json:"assertions"`
	Suggestions    []Suggestion `json:"suggestions"`
	Analyzer       string       `json:"analyzer"`
	CodeRevision   string       `json:"codeRevision"`
	EnvironmentIDs []string     `json:"environmentIds"`
	GeneratedAt    time.Time    `json:"generatedAt"`
	Stale          bool         `json:"stale"`
	StaleReason    string       `json:"staleReason,omitempty"`
}

type Case struct {
	SchemaVersion int           `json:"schemaVersion"`
	ID            string        `json:"id"`
	Signature     string        `json:"signature"`
	Message       string        `json:"message"`
	ErrorType     string        `json:"errorType"`
	Environments  []Environment `json:"environments"`
	Occurrences   []Occurrence  `json:"occurrences"`
	Attempts      []Attempt     `json:"attempts"`
	Evidence      []Evidence    `json:"evidence"`
	Repair        Repair        `json:"repair"`
	Analysis      *Analysis     `json:"analysis,omitempty"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

func (c *Case) EnvironmentByID(id string) (Environment, bool) {
	for _, environment := range c.Environments {
		if environment.ID == id {
			return environment, true
		}
	}
	return Environment{}, false
}

func (c *Case) AttemptByID(id string) (Attempt, bool) {
	for _, attempt := range c.Attempts {
		if attempt.ID == id {
			return attempt, true
		}
	}
	return Attempt{}, false
}

func (c *Case) NoteEnvironment(environment Environment) Environment {
	var matches []Environment
	for _, existing := range c.Environments {
		if existing.Key() == environment.Key() {
			matches = append(matches, existing)
		}
	}
	if len(matches) > 0 {
		for _, existing := range matches {
			if environment.ID == "" || existing.ID == environment.ID {
				return existing
			}
		}
	}
	if environment.ID == "" {
		environment.ID = "env-" + shortHash(environment.Key())
	} else {
		for _, existing := range c.Environments {
			if existing.ID == environment.ID {
				environment.ID = environment.ID + "-" + shortHash(environment.Key())[:6]
				break
			}
		}
	}
	c.Environments = append(c.Environments, environment)
	return environment
}

func (c *Case) LatestEnvironment() Environment {
	if len(c.Environments) == 0 {
		return Environment{}
	}
	return c.Environments[len(c.Environments)-1]
}

func (c *Case) EnvironmentIDs() []string {
	ids := make([]string, 0, len(c.Environments))
	for _, environment := range c.Environments {
		ids = append(ids, environment.ID)
	}
	sort.Strings(ids)
	return ids
}

func (c *Case) MarkAnalysisStale(reason string, now time.Time) {
	if c.Analysis == nil || c.Analysis.Stale {
		return
	}
	c.Analysis.Stale = true
	c.Analysis.StaleReason = reason
	c.Repair.History = append(c.Repair.History, RepairEvent{
		Status:    c.Repair.Status,
		Summary:   "代码或诊断上下文变化，旧结论已过期：" + reason,
		UpdatedAt: now,
	})
	c.Repair.UpdatedAt = now
}

func normalizeSignaturePart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.Join(strings.Fields(value), " ")
	return value
}

func BuildSignature(message string, frames []AlignedFrame) string {
	message = normalizeSignaturePart(message)
	top := ""
	for _, frame := range frames {
		if frame.Line <= 0 {
			continue
		}
		base := filepath.Base(frame.File)
		top = normalizeSignaturePart(frame.Function) + "|" + base
		break
	}
	return shortHash(message + "\x1f" + top)
}

func shortHash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])[:16]
}

func makeID(prefix string) string {
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err == nil {
		return prefix + "-" + hex.EncodeToString(nonce)
	}
	return fmt.Sprintf("%s-%s", prefix, shortHash(fmt.Sprintf("%d", time.Now().UnixNano())))
}
