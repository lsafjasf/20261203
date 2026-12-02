package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Store struct {
	mu sync.RWMutex

	dataDir string
	traces  []Trace
	traceBy map[string]*Trace

	failedSpans      []FailedSpanRecord
	hashCorrelations []HashCorrelation
	access           AccessConfig
	failedSpansFile  string
	correlationsFile string
	accessFile       string
}

type StoreStats struct {
	TraceCount   int `json:"trace_count"`
	SpanCount    int `json:"span_count"`
	FailedSpans  int `json:"failed_spans"`
	Correlations int `json:"correlations"`
}

func NewStore(dataDir string) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = "data"
	}
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	store := &Store{
		dataDir:          dataDir,
		traceBy:          make(map[string]*Trace),
		failedSpansFile:  filepath.Join(dataDir, "failed-spans.json"),
		correlationsFile: filepath.Join(dataDir, "hash-correlations.json"),
		accessFile:       filepath.Join(dataDir, "access-config.json"),
	}

	if err := readJSONIfExists(store.failedSpansFile, &store.failedSpans); err != nil {
		return nil, fmt.Errorf("load failed spans: %w", err)
	}
	if err := readJSONIfExists(store.correlationsFile, &store.hashCorrelations); err != nil {
		return nil, fmt.Errorf("load hash correlations: %w", err)
	}

	store.access = AccessConfig{
		InvestigatorFields: defaultInvestigatorFields(),
		UpdatedAt:          nowUTC(),
		UpdatedBy:          "system",
	}
	if err := readJSONIfExists(store.accessFile, &store.access); err != nil {
		return nil, fmt.Errorf("load access config: %w", err)
	}
	if err := store.persistAccessLocked(); err != nil {
		return nil, err
	}
	return store, nil
}

func readJSONIfExists(path string, target any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func atomicWriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tracewatch-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set temp file permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	return nil
}

func (s *Store) AddTrace(trace Trace, correlations []HashCorrelation) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.traceBy[trace.ID]; exists {
		return fmt.Errorf("trace %q already exists", trace.ID)
	}

	nextFailed := append([]FailedSpanRecord(nil), s.failedSpans...)
	for _, span := range trace.Spans {
		if span.Status != "failed" {
			continue
		}
		record := FailedSpanRecord{
			TraceID:      trace.ID,
			TraceName:    trace.Name,
			SpanID:       span.ID,
			SpanName:     span.Name,
			Kind:         span.Kind,
			Model:        span.Model,
			Status:       span.Status,
			Error:        span.Error,
			Prompt:       span.Prompt,
			StartedAt:    span.StartedAt,
			DurationMS:   span.DurationMS,
			LastObserved: nowUTC(),
		}
		nextFailed = upsertFailedSpan(nextFailed, record)
	}
	sort.SliceStable(nextFailed, func(i, j int) bool {
		return nextFailed[i].LastObserved.After(nextFailed[j].LastObserved)
	})

	nextCorrelations := append([]HashCorrelation(nil), s.hashCorrelations...)
	seen := make(map[string]struct{}, len(nextCorrelations))
	for _, item := range nextCorrelations {
		seen[correlationKey(item)] = struct{}{}
	}
	for _, item := range correlations {
		key := correlationKey(item)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		nextCorrelations = append(nextCorrelations, item)
	}

	if err := atomicWriteJSON(s.failedSpansFile, nextFailed); err != nil {
		return fmt.Errorf("persist failed spans: %w", err)
	}
	if err := atomicWriteJSON(s.correlationsFile, nextCorrelations); err != nil {
		return fmt.Errorf("persist hash correlations: %w", err)
	}

	copied := cloneTrace(trace)
	s.traces = append(s.traces, copied)
	s.traceBy[trace.ID] = &s.traces[len(s.traces)-1]
	s.failedSpans = nextFailed
	s.hashCorrelations = nextCorrelations
	return nil
}

func correlationKey(item HashCorrelation) string {
	return item.Hash + "|" + item.TraceID + "|" + item.SpanID + "|" + item.Field
}

func upsertFailedSpan(records []FailedSpanRecord, record FailedSpanRecord) []FailedSpanRecord {
	for i := range records {
		if records[i].SpanID == record.SpanID {
			records[i] = record
			return records
		}
	}
	return append(records, record)
}

func cloneTrace(trace Trace) Trace {
	cloned := trace
	cloned.Spans = append([]Span(nil), trace.Spans...)
	for i := range cloned.Spans {
		cloned.Spans[i].Tool = cloneTool(cloned.Spans[i].Tool)
		cloned.Spans[i].Attributes = cloneMap(cloned.Spans[i].Attributes)
	}
	return cloned
}

func cloneTool(tool *ToolCall) *ToolCall {
	if tool == nil {
		return nil
	}
	copied := *tool
	copied.Arguments = cloneMap(tool.Arguments)
	return &copied
}

func cloneMap(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	output := make(map[string]any, len(input))
	for key, value := range input {
		switch typed := value.(type) {
		case map[string]any:
			output[key] = cloneMap(typed)
		case []any:
			items := make([]any, len(typed))
			for i, item := range typed {
				switch nested := item.(type) {
				case map[string]any:
					items[i] = cloneMap(nested)
				default:
					items[i] = nested
				}
			}
			output[key] = items
		default:
			output[key] = typed
		}
	}
	return output
}

func (s *Store) GetTrace(id string) (Trace, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	trace, ok := s.traceBy[id]
	if !ok {
		return Trace{}, false
	}
	return cloneTrace(*trace), true
}

func (s *Store) Traces() []Trace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Trace, 0, len(s.traces))
	for _, trace := range s.traces {
		out = append(out, cloneTrace(trace))
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

func (s *Store) FailedSpans() []FailedSpanRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]FailedSpanRecord(nil), s.failedSpans...)
}

func (s *Store) Correlations() []HashCorrelation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]HashCorrelation(nil), s.hashCorrelations...)
}

func (s *Store) Stats() StoreStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	spanCount := 0
	for _, trace := range s.traces {
		spanCount += len(trace.Spans)
	}
	return StoreStats{
		TraceCount:   len(s.traces),
		SpanCount:    spanCount,
		FailedSpans:  len(s.failedSpans),
		Correlations: len(s.hashCorrelations),
	}
}

func (s *Store) Access() AccessConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return AccessConfig{
		InvestigatorFields: append([]string(nil), s.access.InvestigatorFields...),
		UpdatedAt:          s.access.UpdatedAt,
		UpdatedBy:          s.access.UpdatedBy,
	}
}

func (s *Store) UpdateAccess(fields []string, actor string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := AccessConfig{
		InvestigatorFields: append([]string(nil), fields...),
		UpdatedAt:          nowUTC(),
		UpdatedBy:          actor,
	}
	previous := s.access
	s.access = next
	if err := s.persistAccessLocked(); err != nil {
		s.access = previous
		return err
	}
	return nil
}

func (s *Store) persistAccessLocked() error {
	if err := atomicWriteJSON(s.accessFile, s.access); err != nil {
		return fmt.Errorf("persist access config: %w", err)
	}
	return nil
}
