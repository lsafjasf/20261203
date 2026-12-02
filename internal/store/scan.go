package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"codereview/internal/models"
	"codereview/internal/suggest"
)

// MergeInput is one thread plus the mock suggestion computed by the scanner.
type MergeInput struct {
	Thread          models.Thread
	CategorySuggest string
	SeveritySuggest string
}

// MergeResult reports what the merge transaction did.
type MergeResult struct {
	Added       int
	Merged      int
	Reactivated int
}

// findingKey groups threads pointing at the same file and line.
func findingKey(file string, line int) string {
	return fmt.Sprintf("%s:%d", file, line)
}

// MergeThreads atomically folds scanned threads into findings.
//
// Rules:
//   - threads with the same file+line are merged into one finding, every thread
//     is preserved as a Source (provenance is never dropped);
//   - resolved findings are never reopened automatically; new threads on the
//     same location are still appended as sources for the audit trail;
//   - human category/severity and severity locks are never overwritten.
func (s *Store) MergeThreads(inputs []MergeInput) (MergeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var result MergeResult
	index := map[string]*models.Finding{}
	for _, f := range s.findings {
		index[findingKey(f.File, f.Line)] = f
	}

	now := time.Now()
	for _, in := range inputs {
		t := in.Thread
		key := findingKey(t.File, t.Line)
		source := models.Source{
			ThreadID:  t.ID,
			Author:    t.Author,
			Body:      t.Body,
			CreatedAt: t.CreatedAt,
			UpdatedAt: t.UpdatedAt,
		}

		f := index[key]
		if f == nil {
			f = &models.Finding{
				ID:                newFindingID(t.File, t.Line),
				File:              t.File,
				Line:              t.Line,
				Category:          in.CategorySuggest,
				CategorySuggested: in.CategorySuggest,
				Severity:          in.SeveritySuggest,
				SeveritySuggested: in.SeveritySuggest,
				Status:            models.StatusOpen,
				Sources:           []models.Source{source},
				Comment:           t.Body,
				CreatedAt:         now,
				UpdatedAt:         now,
			}
			s.findings = append(s.findings, f)
			index[key] = f
			result.Added++
			continue
		}

		// Existing finding: dedupe by thread id, keep every distinct source.
		seen := false
		for _, src := range f.Sources {
			if src.ThreadID == t.ID {
				seen = true
				break
			}
		}
		if !seen {
			f.Sources = append(f.Sources, source)
			result.Merged++
		}

		// Refresh mock suggestions by merging signals from every thread on
		// this location; humans keep control of the applied values.
		if s.suggester != nil {
			merged := s.suggester.Merge(
				suggest.Suggestion{Category: f.CategorySuggested, Severity: f.SeveritySuggested},
				suggest.Suggestion{Category: in.CategorySuggest, Severity: in.SeveritySuggest},
			)
			f.CategorySuggested = merged.Category
			f.SeveritySuggested = merged.Severity
		} else {
			f.CategorySuggested = in.CategorySuggest
			f.SeveritySuggested = in.SeveritySuggest
		}

		if f.Status != models.StatusResolved {
			f.Status = models.StatusOpen
			f.Stale = false
			result.Reactivated++
		}
		f.UpdatedAt = now
	}

	if err := s.persist(); err != nil {
		return result, err
	}
	return result, nil
}

// MarkStale flags unresolved findings whose source file disappeared.
// Resolved findings stay untouched (nothing reopens them).
func (s *Store) MarkStale(deletedFiles []string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gone := map[string]bool{}
	for _, f := range deletedFiles {
		gone[f] = true
	}
	count := 0
	for _, f := range s.findings {
		if gone[f.File] && f.Status != models.StatusResolved && !f.Stale {
			f.Stale = true
			f.UpdatedAt = time.Now()
			count++
		}
	}
	if count > 0 {
		if err := s.persist(); err != nil {
			return 0, err
		}
	}
	return count, nil
}

// RememberFiles batch-updates file hash state and thread-file mtimes.
func (s *Store) RememberFiles(hashes map[string]models.FileState, threads map[string]time.Time, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range hashes {
		s.state.Files[k] = v
	}
	for k, v := range threads {
		s.state.ThreadFiles[k] = v
	}
	s.state.Scans++
	s.state.LastScanAt = &at
	return s.persist()
}

// HashBytes is the content hash used for change detection.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newFindingID(file string, line int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", file, line, time.Now().UnixNano())))
	return "f_" + hex.EncodeToString(sum[:])[:12]
}
