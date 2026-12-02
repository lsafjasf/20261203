package diag

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("diagnostic case not found")

type FrameInput struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
}

type ErrorReport struct {
	Message     string       `json:"message"`
	ErrorType   string       `json:"errorType"`
	StackTrace  string       `json:"stackTrace"`
	Stack       string       `json:"stack"`
	Frames      []FrameInput `json:"frames"`
	Signature   string       `json:"signature"`
	Environment Environment  `json:"environment"`
	Code        CodeVersion  `json:"code"`
}

type EvidenceInput struct {
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	Content string `json:"content"`
}

type AttemptInput struct {
	Name        string          `json:"name"`
	Step        string          `json:"step"`
	Outcome     string          `json:"outcome"`
	ErrorText   string          `json:"errorText"`
	DurationMS  int64           `json:"durationMs"`
	StartedAt   time.Time       `json:"startedAt"`
	Environment Environment     `json:"environment"`
	Code        CodeVersion     `json:"code"`
	RetryOf     string          `json:"retryOf"`
	Evidence    []EvidenceInput `json:"evidence"`
}

type AddEvidenceInput struct {
	AttemptID   string      `json:"attemptId"`
	Kind        string      `json:"kind"`
	Summary     string      `json:"summary"`
	Content     string      `json:"content"`
	Environment Environment `json:"environment"`
	Code        CodeVersion `json:"code"`
}

type RepairInput struct {
	Status  string `json:"status"`
	Summary string `json:"summary"`
}

type CodeUpdateInput struct {
	Revision string `json:"revision"`
	Branch   string `json:"branch"`
	Dirty    bool   `json:"dirty"`
}

type ReanalyzeInput struct {
	Code CodeVersion `json:"code"`
}

type Service struct {
	store       *Store
	aligner     *Aligner
	analyzer    Analyzer
	currentCode CodeVersion
	defaultEnv  Environment
	mu          sync.Mutex
}

func NewService(store *Store, aligner *Aligner, analyzer Analyzer, code CodeVersion) *Service {
	if analyzer == nil {
		analyzer = LocalMock{}
	}
	code.CapturedAt = codeTime(code.CapturedAt)
	if code.Revision == "" {
		code.Revision = "dev"
	}
	return &Service{
		store:       store,
		aligner:     aligner,
		analyzer:    analyzer,
		currentCode: code,
		defaultEnv: Environment{
			OS:             runtime.GOOS,
			Arch:           runtime.GOARCH,
			GoVersion:      "go1.24",
			ServiceVersion: "diagnosticcase",
		},
	}
}

func (s *Service) CurrentCode() CodeVersion {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.currentCode
}

func (s *Service) DefaultEnvironment() Environment {
	environment := s.defaultEnv
	environment.ID = "local-" + runtime.GOOS + "-" + runtime.GOARCH
	return environment
}

func (s *Service) SetCode(input CodeUpdateInput) (CodeVersion, error) {
	input.Revision = strings.TrimSpace(input.Revision)
	if input.Revision == "" {
		return CodeVersion{}, fmt.Errorf("code revision is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	previous := s.currentCode
	s.currentCode = CodeVersion{
		Revision:   input.Revision,
		Branch:     strings.TrimSpace(input.Branch),
		Dirty:      input.Dirty,
		CapturedAt: now,
	}
	if previous.Key() == s.currentCode.Key() {
		return s.currentCode, nil
	}
	cases, err := s.store.List()
	if err != nil {
		return CodeVersion{}, err
	}
	for _, item := range cases {
		if item.Analysis == nil || item.Analysis.CodeRevision == s.currentCode.Revision {
			continue
		}
		reason := fmt.Sprintf("代码版本由 %s 变为 %s，请基于新版本重新分析。", previous.ShortRevision(), s.currentCode.ShortRevision())
		if previous.Revision == s.currentCode.Revision {
			reason = fmt.Sprintf("代码版本状态发生变化（%s），请基于当前版本重新分析。", previous.Key())
		}
		item.MarkAnalysisStale(reason, now)
		item.UpdatedAt = now
		if err := s.store.Save(item); err != nil {
			return CodeVersion{}, err
		}
	}
	return s.currentCode, nil
}

func (s *Service) Ingest(report ErrorReport) (*Case, error) {
	report.Message = strings.TrimSpace(report.Message)
	if report.Message == "" {
		return nil, fmt.Errorf("message is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	report.Code = s.resolveCode(report.Code, now)

	rawFrames := make([]RawFrame, 0, len(report.Frames)+16)
	for _, frame := range report.Frames {
		if strings.TrimSpace(frame.File) == "" || frame.Line <= 0 {
			continue
		}
		rawFrames = append(rawFrames, RawFrame{
			Function: frame.Function,
			File:     frame.File,
			Line:     frame.Line,
			Column:   frame.Column,
		})
	}
	stack := report.StackTrace
	if stack == "" {
		stack = report.Stack
	}
	if len(rawFrames) == 0 && strings.TrimSpace(stack) != "" {
		rawFrames = ParseStackTrace(stack)
	}
	frames, alignment := s.aligner.Align(rawFrames)
	errorType := strings.TrimSpace(report.ErrorType)
	if errorType == "" {
		errorType = errorTypeFromMessage(report.Message)
	}
	signature := strings.TrimSpace(report.Signature)
	if signature == "" {
		signature = BuildSignature(report.Message, frames)
	}
	if signature == "" {
		return nil, fmt.Errorf("cannot build error signature")
	}

	item, err := s.store.Get(caseIDForSignature(signature))
	if errors.Is(err, ErrNotFound) {
		item = &Case{
			SchemaVersion: SchemaVersion,
			ID:            caseIDForSignature(signature),
			Signature:     signature,
			Message:       report.Message,
			ErrorType:     errorType,
			Environments:  []Environment{},
			Occurrences:   []Occurrence{},
			Attempts:      []Attempt{},
			Evidence:      []Evidence{},
			Repair:        Repair{Status: "open", Summary: "等待排查", UpdatedAt: now, History: []RepairEvent{{Status: "open", Summary: "创建诊断案例", UpdatedAt: now}}},
			CreatedAt:     now,
			UpdatedAt:     now,
		}
	} else if err != nil {
		return nil, err
	} else if item.Signature != signature {
		return nil, fmt.Errorf("case id collision for signature %s", signature)
	}

	report.Environment = item.NoteEnvironment(s.canonicalEnvironment(item, report.Environment))
	occurrence := Occurrence{
		ID:          makeID("occ"),
		Message:     report.Message,
		ErrorType:   errorType,
		StackTrace:  stack,
		Frames:      frames,
		Environment: report.Environment,
		Code:        report.Code,
		Alignment:   alignment,
		CapturedAt:  now,
	}
	item.Occurrences = append(item.Occurrences, occurrence)
	item.UpdatedAt = now

	s.expireOrRefresh(item, report.Code, now)
	if err := s.store.Save(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) resolveEnvironment(environment Environment) Environment {
	fallback := s.DefaultEnvironment()
	if strings.TrimSpace(environment.OS) == "" {
		environment.OS = fallback.OS
	}
	if strings.TrimSpace(environment.Arch) == "" {
		environment.Arch = fallback.Arch
	}
	if strings.TrimSpace(environment.GoVersion) == "" {
		environment.GoVersion = fallback.GoVersion
	}
	if strings.TrimSpace(environment.ServiceVersion) == "" {
		environment.ServiceVersion = fallback.ServiceVersion
	}
	return environment
}

func (s *Service) canonicalEnvironment(item *Case, environment Environment) Environment {
	if !environment.HasDetails() {
		if latest := item.LatestEnvironment(); latest.HasDetails() {
			return latest
		}
		return s.resolveEnvironment(Environment{})
	}
	if existing, found := item.EnvironmentByID(strings.TrimSpace(environment.ID)); found {
		if strings.TrimSpace(environment.OS) == "" {
			environment.OS = existing.OS
		}
		if strings.TrimSpace(environment.Arch) == "" {
			environment.Arch = existing.Arch
		}
		if strings.TrimSpace(environment.GoVersion) == "" {
			environment.GoVersion = existing.GoVersion
		}
		if strings.TrimSpace(environment.ServiceVersion) == "" {
			environment.ServiceVersion = existing.ServiceVersion
		}
		if strings.TrimSpace(environment.Host) == "" {
			environment.Host = existing.Host
		}
	}
	return s.resolveEnvironment(environment)
}

func (s *Service) resolveCode(code CodeVersion, now time.Time) CodeVersion {
	current := s.currentCode
	if strings.TrimSpace(code.Revision) == "" {
		code.Revision = current.Revision
	}
	if strings.TrimSpace(code.Branch) == "" {
		code.Branch = current.Branch
	}
	code.CapturedAt = codeTime(code.CapturedAt)
	if code.CapturedAt.IsZero() {
		code.CapturedAt = now
	}
	return code
}

func (s *Service) refreshAnalysis(item *Case, code CodeVersion, now time.Time) {
	analysis := s.analyzer.Analyze(AnalysisInput{Case: item, Code: code, GeneratedAt: now})
	item.Analysis = &analysis
}

func caseIDForSignature(signature string) string {
	return "case-" + shortHash(strings.TrimSpace(signature))
}

func codeTime(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return value.UTC()
}

func errorTypeFromMessage(message string) string {
	firstLine := strings.TrimSpace(strings.SplitN(message, "\n", 2)[0])
	firstLine = strings.TrimPrefix(firstLine, "panic: ")
	parts := strings.SplitN(firstLine, ":", 2)
	if len(parts) == 1 {
		return firstLine
	}
	return strings.TrimSpace(parts[0])
}
