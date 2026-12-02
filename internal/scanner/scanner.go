// Package scanner reads source files and review-comment thread JSON files
// concurrently, keeps an incremental hash index, and merges findings via the
// store. Resolved findings are owned by humans and never reopened here.
package scanner

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"codereview/internal/models"
	"codereview/internal/store"
	"codereview/internal/suggest"
)

// Config locates the scanned tree and thread directory.
type Config struct {
	SourceDir   string
	ThreadDir   string
	Workers     int
	CodeSuffix  map[string]bool
	ForceRescan bool
}

// Scanner coordinates concurrent file discovery, hashing and merging.
type Scanner struct {
	cfg       Config
	store     *store.Store
	suggester suggest.Suggester
	workers   int
}

// SetForce toggles a full rescan for the next Scan call.
func (sc *Scanner) SetForce(force bool) { sc.cfg.ForceRescan = force }

// New builds a scanner with the local mock suggester.
func New(cfg Config, st *store.Store, sg suggest.Suggester) *Scanner {
	if cfg.Workers <= 0 {
		cfg.Workers = runtime.GOMAXPROCS(0)
		if cfg.Workers < 2 {
			cfg.Workers = 2
		}
	}
	if cfg.CodeSuffix == nil {
		cfg.CodeSuffix = map[string]bool{
			".go": true, ".js": true, ".ts": true, ".py": true,
			".java": true, ".rb": true, ".rs": true, ".c": true,
			".cc": true, ".cpp": true, ".h": true,
		}
	}
	return &Scanner{cfg: cfg, store: st, suggester: sg, workers: cfg.Workers}
}

type fileJob struct {
	rel  string
	abs  string
	info fs.FileInfo
}

type fileHash struct {
	rel   string
	hash  string
	lines int
	mtime time.Time
	err   error
}

// hashSourceFiles walks the source tree and hashes code files in a worker pool.
// Only files whose hash differs from the stored index are returned as changed.
func (sc *Scanner) hashSourceFiles() ([]string, []string, map[string]models.FileState, error) {
	var jobs []fileJob
	err := filepath.WalkDir(sc.cfg.SourceDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !sc.cfg.CodeSuffix[filepath.Ext(path)] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(sc.cfg.SourceDir, path)
		if err != nil {
			return err
		}
		jobs = append(jobs, fileJob{rel: filepath.ToSlash(rel), abs: path, info: info})
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}

	jobsCh := make(chan fileJob)
	results := make([]fileHash, 0, len(jobs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range sc.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobsCh {
				data, err := os.ReadFile(job.abs)
				if err != nil {
					mu.Lock()
					results = append(results, fileHash{rel: job.rel, err: err})
					mu.Unlock()
					continue
				}
				hash := store.HashBytes(data)
				mu.Lock()
				results = append(results, fileHash{
					rel: job.rel, hash: hash,
					lines: countLines(data), mtime: job.info.ModTime(),
				})
				mu.Unlock()
			}
		}()
	}
	for _, job := range jobs {
		jobsCh <- job
	}
	close(jobsCh)
	wg.Wait()

	sort.Slice(results, func(i, j int) bool { return results[i].rel < results[j].rel })

	_, state := sc.store.Snapshot()
	changed := make([]string, 0)
	deleted := make([]string, 0)
	all := make(map[string]models.FileState, len(results))
	seen := map[string]bool{}
	for _, r := range results {
		if r.err != nil {
			return nil, nil, nil, r.err
		}
		seen[r.rel] = true
		all[r.rel] = models.FileState{Hash: r.hash, Lines: r.lines, UpdatedAt: r.mtime}
		known, ok := state.Files[r.rel]
		if sc.cfg.ForceRescan || !ok || known.Hash != r.hash {
			changed = append(changed, r.rel)
		}
	}
	for rel := range state.Files {
		if !seen[rel] {
			deleted = append(deleted, rel)
		}
	}
	sort.Strings(deleted)
	return changed, deleted, all, nil
}

func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if !bytes.HasSuffix(data, []byte{'\n'}) {
		n++
	}
	return n
}

func (sc *Scanner) listThreadFiles() ([]string, error) {
	entries, err := os.ReadDir(sc.cfg.ThreadDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			paths = append(paths, filepath.Join(sc.cfg.ThreadDir, e.Name()))
		}
	}
	sort.Strings(paths)
	return paths, nil
}
