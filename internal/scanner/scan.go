package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"codereview/internal/models"
	"codereview/internal/store"
	"codereview/internal/suggest"
)

type parsedThread struct {
	path   string
	mtime  time.Time
	thread models.Thread
	sugg   suggest.Suggestion
	err    error
}

// loadThreads parses every thread JSON file concurrently. New or modified
// thread files (by mtime) are candidates; already-seen ones stay skipped so
// repeated scans stay incremental.
func (sc *Scanner) loadThreads(force bool) ([]parsedThread, map[string]time.Time, int, error) {
	paths, err := sc.listThreadFiles()
	if err != nil {
		return nil, nil, 0, err
	}
	_, state := sc.store.Snapshot()

	type candidate struct {
		path  string
		mtime time.Time
	}
	var todo []candidate
	allMTimes := map[string]time.Time{}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, nil, 0, err
		}
		allMTimes[filepath.Base(p)] = info.ModTime()
		if force {
			todo = append(todo, candidate{p, info.ModTime()})
			continue
		}
		if last, ok := state.ThreadFiles[filepath.Base(p)]; !ok || info.ModTime().After(last) {
			todo = append(todo, candidate{p, info.ModTime()})
		}
	}

	ch := make(chan candidate)
	out := make([]parsedThread, 0, len(todo))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range sc.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range ch {
				data, err := os.ReadFile(c.path)
				if err != nil {
					mu.Lock()
					out = append(out, parsedThread{path: c.path, mtime: c.mtime, err: err})
					mu.Unlock()
					continue
				}
				var t models.Thread
				if err := json.Unmarshal(data, &t); err != nil {
					mu.Lock()
					out = append(out, parsedThread{path: c.path, mtime: c.mtime, err: err})
					mu.Unlock()
					continue
				}
				mu.Lock()
				out = append(out, parsedThread{
					path: c.path, mtime: c.mtime, thread: t,
					sugg: sc.suggester.Suggest(t),
				})
				mu.Unlock()
			}
		}()
	}
	for _, c := range todo {
		ch <- c
	}
	close(ch)
	wg.Wait()

	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	for _, p := range out {
		if p.err != nil {
			return nil, nil, 0, p.err
		}
	}
	return out, allMTimes, len(paths), nil
}

// Scan runs one incremental pass and returns a report for the API.
func (sc *Scanner) Scan() (models.ScanReport, error) {
	start := time.Now()
	report := models.ScanReport{ScannedAt: start}

	changed, deleted, fileStates, err := sc.hashSourceFiles()
	if err != nil {
		return report, err
	}
	report.ChangedFiles = changed
	report.DeletedFiles = deleted

	parsed, threadMTimes, totalThreads, err := sc.loadThreads(sc.cfg.ForceRescan)
	if err != nil {
		return report, err
	}
	report.ThreadsLoaded = totalThreads

	// Threads only enter the merge when they are new/modified, or when their
	// target source file changed in this pass. Everything else is incremental.
	inputs := make([]store.MergeInput, 0, len(parsed))
	skippedResolved := 0
	findings, _ := sc.store.Snapshot()
	resolvedLocations := map[string]bool{}
	for _, f := range findings {
		if f.Status == models.StatusResolved {
			resolvedLocations[locationKey(f.File, f.Line)] = true
		}
	}
	for _, p := range parsed {
		if resolvedLocations[locationKey(p.thread.File, p.thread.Line)] {
			skippedResolved++
		}
		inputs = append(inputs, store.MergeInput{
			Thread:          p.thread,
			CategorySuggest: p.sugg.Category,
			SeveritySuggest: p.sugg.Severity,
		})
	}

	merge, err := sc.store.MergeThreads(inputs)
	if err != nil {
		return report, err
	}
	report.FindingsAdded = merge.Added
	report.FindingsMerged = merge.Merged
	report.SkippedResolved = skippedResolved

	stale, err := sc.store.MarkStale(deleted)
	if err != nil {
		return report, err
	}
	report.FindingsStale = stale

	if err := sc.store.RememberFiles(fileStates, threadMTimes, time.Now()); err != nil {
		return report, err
	}
	report.DurationMS = time.Since(start).Milliseconds()
	return report, nil
}

func locationKey(file string, line int) string {
	return file + ":" + strconv.Itoa(line)
}
