// Package analyzer orchestrates one commit analysis: baseline-aware
// diffs, stable file identities, per-file summaries and fault-tolerant
// persistence. Completed summary files are never discarded when another
// file fails, and re-submitting a commit is a no-op.
package analyzer

import (
	"path/filepath"
	"strings"
	"time"

	"codesum/internal/gitattr"
	"codesum/internal/mockgen"
	"codesum/internal/model"
	"codesum/internal/store"
	"codesum/internal/symbols"
)

// Analyzer ties git access to the JSON store.
type Analyzer struct {
	repo      string
	store     *store.Store
	state     *model.State
	targetSHA string
	baseline  string
	dataRoot  string
}

// Result reports what one analyze invocation changed.
type Result struct {
	SHA            string              `json:"sha"`
	ShortSHA       string              `json:"shortSha"`
	Baseline       string              `json:"baseline"`
	Duplicate      bool                `json:"duplicate"`
	Diffs          []model.DiffEntry   `json:"diffs"`
	Failures       []model.FileFailure `json:"failures,omitempty"`
	SummariesSaved int                 `json:"summariesSaved"`
	RevisionBumps  int                 `json:"revisionBumps"`
	PartialFailure bool                `json:"partialFailure"`
}

// New constructs an analyzer over an opened store. dataRoot is excluded
// from analysis so generated JSON documents are never treated as source.
func New(repo, dataRoot string, st *store.Store, state *model.State) *Analyzer {
	return &Analyzer{repo: repo, store: st, state: state, dataRoot: dataRoot}
}

// Analyze processes one commit. A previously analyzed commit is returned
// as a duplicate without counters or summaries being touched.
func (a *Analyzer) Analyze(rev string) (*Result, error) {
	sha, err := gitattr.Resolve(a.repo, rev)
	if err != nil {
		return nil, err
	}
	if existing := a.state.Commits[sha]; existing != nil {
		a.state.DuplicateHits++
		if err := a.store.SaveState(a.state); err != nil {
			return nil, err
		}
		return &Result{
			SHA:       sha,
			ShortSHA:  existing.ShortSHA,
			Baseline:  existing.Baseline,
			Duplicate: true,
			Diffs:     existing.Diffs,
		}, nil
	}

	meta, err := gitattr.Meta(a.repo, sha)
	if err != nil {
		return nil, err
	}
	a.state.RepoPath = a.repo
	a.targetSHA = sha
	a.baseline = meta.Parent
	changes, err := gitattr.Diff(a.repo, meta.Parent, sha)
	if err != nil {
		return nil, err
	}
	plans, err := a.buildPlans(a.state, changes, meta.Parent)
	if err != nil {
		return nil, err
	}

	result := &Result{SHA: sha, ShortSHA: short(sha), Baseline: meta.Parent}
	record := &model.CommitRecord{
		SHA:         sha,
		ShortSHA:    short(sha),
		Parent:      meta.Parent,
		Baseline:    meta.Parent,
		Author:      meta.Author,
		Subject:     meta.Subject,
		CommittedAt: meta.Committed,
		AnalyzedAt:  time.Now().UTC(),
	}

	for _, entry := range plans {
		effectiveStatus := entry.change.Status
		if entry.originID != "" && entry.record == nil {
			effectiveStatus = "C" // split child: fresh id derived from origin
		}
		if a.isDataPath(targetPath(entry.change)) {
			continue
		}
		diff := model.DiffEntry{
			Path:       targetPath(entry.change),
			OldPath:    entry.change.OldPath,
			FileID:     entry.fileID,
			ChangeType: changeLabel(effectiveStatus),
			Additions:  entry.change.Add,
			Deletions:  entry.change.Del,
		}
		result.Diffs = append(result.Diffs, diff)
		record.Diffs = append(record.Diffs, diff)

		if entry.change.Status == "D" {
			a.markDeleted(entry)
			continue
		}
		summary, failure := a.analyzeFile(entry, effectiveStatus)
		if failure != nil {
			result.Failures = append(result.Failures, *failure)
			record.Failures = append(record.Failures, *failure)
			continue
		}
		if err := a.store.SaveSummary(summary); err != nil {
			failure := &model.FileFailure{Path: diff.Path, Error: err.Error()}
			result.Failures = append(result.Failures, *failure)
			record.Failures = append(record.Failures, *failure)
			continue
		}
		a.applyMapping(entry, summary)
		result.SummariesSaved++
		result.RevisionBumps++
	}

	result.PartialFailure = len(result.Failures) > 0
	a.state.Commits[sha] = record
	a.state.Order = append(a.state.Order, sha)
	a.state.AnalyzeCount++
	a.state.SummaryCount += result.SummariesSaved
	if err := a.store.SaveState(a.state); err != nil {
		return nil, err
	}
	return result, nil
}

func (a *Analyzer) analyzeFile(entry plan, status string) (*model.FileSummary, *model.FileFailure) {
	path := targetPath(entry.change)
	blob, err := gitattr.Blob(a.repo, a.targetSHA, path)
	if err != nil {
		return nil, &model.FileFailure{Path: path, Error: err.Error()}
	}
	syms, lines, parseErr := symbols.Parse(path, blob)
	if parseErr != nil && filepath.Ext(path) == ".go" {
		return nil, &model.FileFailure{Path: path, Error: parseErr.Error()}
	}

	baselineSyms := []model.Symbol{}
	if a.baseline != "" && entry.change.OldPath != "" && entry.change.Status != "A" {
		if old, err := gitattr.Blob(a.repo, a.baseline, entry.change.OldPath); err == nil {
			if oldSymbols, _, err := symbols.Parse(entry.change.OldPath, old); err == nil {
				baselineSyms = oldSymbols
			}
		}
	}

	previousRevisions := 0
	if entry.record != nil {
		previousRevisions = entry.record.Revisions
	}
	return &model.FileSummary{
		FileID:        entry.fileID,
		Path:          path,
		Revisions:     previousRevisions + 1,
		Language:      symbols.Language(path),
		LineCount:     lines,
		LastCommit:    a.targetSHA,
		Symbols:       syms,
		SymbolChanges: symbols.Diff(baselineSyms, syms),
		Mock: mockgen.Insight(status, path,
			entry.change.Add, entry.change.Del),
		GeneratedAt: time.Now().UTC(),
	}, nil
}

func (a *Analyzer) applyMapping(entry plan, summary *model.FileSummary) {
	path := targetPath(entry.change)
	if entry.record != nil {
		delete(a.state.PathIndex, entry.change.OldPath)
		entry.record.Path = path
		entry.record.Status = "active"
		entry.record.LastSeen = a.targetSHA
		entry.record.SummaryID = summary.FileID
		entry.record.Revisions = summary.Revisions
		if entry.change.Status == "R" {
			entry.record.RenamedFrom = entry.change.OldPath
		}
		a.state.PathIndex[path] = entry.record.ID
		return
	}
	record := &model.FileRecord{
		ID:        entry.fileID,
		Path:      path,
		OriginID:  entry.originID,
		Status:    "active",
		FirstSeen: a.targetSHA,
		LastSeen:  a.targetSHA,
		SummaryID: entry.fileID,
		Revisions: 1,
	}
	a.state.Files[entry.fileID] = record
	a.state.PathIndex[path] = entry.fileID
}

func (a *Analyzer) markDeleted(entry plan) {
	if entry.record == nil {
		return
	}
	delete(a.state.PathIndex, entry.change.OldPath)
	entry.record.Status = "deleted"
	entry.record.LastSeen = a.targetSHA
}

func targetPath(change gitattr.Change) string {
	if change.NewPath != "" {
		return change.NewPath
	}
	return change.OldPath
}

// isDataPath reports whether a repo-relative path belongs to the data
// directory, which may live inside the analyzed repository.
func (a *Analyzer) isDataPath(path string) bool {
	if a.dataRoot == "" {
		return false
	}
	rel, err := filepath.Rel(a.repo, a.dataRoot)
	if err != nil || rel == "." || rel == "" {
		return false
	}
	rel = filepath.ToSlash(rel)
	path = filepath.ToSlash(path)
	return path == rel || strings.HasPrefix(path, rel+"/")
}

func changeLabel(status string) string {
	switch status {
	case "A":
		return "added"
	case "M":
		return "modified"
	case "D":
		return "deleted"
	case "R":
		return "renamed"
	case "C":
		return "split"
	case "T":
		return "type-changed"
	default:
		return "status-" + status
	}
}

func short(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
