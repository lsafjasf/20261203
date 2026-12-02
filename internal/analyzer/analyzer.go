package analyzer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"example.com/codexplain/internal/domain"
)

type Options struct {
	Previous  *domain.Snapshot
	Overrides map[string]string
}

type Result struct {
	Snapshot *domain.Snapshot
	Files    map[string]FileVersionChange
}

type FileVersionChange struct {
	Path       string `json:"path"`
	OldVersion int    `json:"oldVersion"`
	NewVersion int    `json:"newVersion"`
	OldDigest  string `json:"oldDigest"`
	NewDigest  string `json:"newDigest"`
	Changed    bool   `json:"changed"`
	Added      bool   `json:"added"`
	Removed    bool   `json:"removed"`
}

func Scan(root string, opts Options) (*Result, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("workspace: %w", err)
	}
	if info.IsDir() == false {
		return nil, errors.New("workspace must be a directory")
	}

	files, err := sourceFiles(root)
	if err != nil {
		return nil, err
	}
	deps, err := dependencySnapshot(root, opts.Overrides)
	if err != nil {
		return nil, err
	}

	parsed, err := parseFiles(root, files)
	if err != nil {
		return nil, err
	}
	assignIdentities(parsed, opts.Previous, deps)
	resolveCalls(parsed)

	revision := 1
	oldFiles := map[string]domain.FileVersion{}
	if opts.Previous != nil {
		revision = opts.Previous.Revision + 1
		oldFiles = opts.Previous.Files
	}
	versions := make(map[string]domain.FileVersion)
	changes := make(map[string]FileVersionChange)
	for _, file := range parsed.Files {
		version := 1
		if old, ok := oldFiles[file.Path]; ok {
			version = old.Version
			changes[file.Path] = FileVersionChange{
				Path: file.Path, OldVersion: old.Version, NewVersion: old.Version,
				OldDigest: old.Digest, NewDigest: file.Digest,
			}
		} else {
			changes[file.Path] = FileVersionChange{
				Path: file.Path, NewVersion: 1, NewDigest: file.Digest, Added: true,
			}
		}
		change := changes[file.Path]
		if change.OldDigest != file.Digest {
			if !change.Added {
				version++
			}
			change.Changed = true
			change.NewVersion = version
			change.NewDigest = file.Digest
		}
		changes[file.Path] = change
		versions[file.Path] = domain.FileVersion{
			Path: file.Path, Version: version, Digest: file.Digest, Lines: file.Lines,
		}
	}
	for path, old := range oldFiles {
		if _, ok := changes[path]; !ok {
			changes[path] = FileVersionChange{
				Path: path, OldVersion: old.Version, NewVersion: old.Version,
				OldDigest: old.Digest, Removed: true,
			}
		}
	}

	symbols := make([]domain.Symbol, 0, len(parsed.Symbols))
	for _, item := range parsed.Symbols {
		symbols = append(symbols, item.Symbol)
	}
	graph := buildGraph(revision, symbols, parsed.Edges)
	snapshot := &domain.Snapshot{
		ID:           graph.Digest[:16],
		Revision:     revision,
		CreatedAt:    time.Now().UTC(),
		Files:        versions,
		Dependencies: deps,
		Graph:        graph,
	}
	snapshot.Digest = snapshotDigest(snapshot)
	return &Result{Snapshot: snapshot, Files: changes}, nil
}

func sourceFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (name == "vendor" || name == "node_modules" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk workspace: %w", err)
	}
	sort.Strings(files)
	return files, nil
}

func relativePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func snapshotDigest(snapshot *domain.Snapshot) string {
	payload := struct {
		Files    map[string]domain.FileVersion `json:"files"`
		Deps     domain.DependencySnapshot     `json:"dependencies"`
		Graph    string                        `json:"graph"`
		Revision int                           `json:"revision"`
	}{
		Files: snapshot.Files, Deps: snapshot.Dependencies,
		Graph: snapshot.Graph.Digest, Revision: snapshot.Revision,
	}
	data, _ := json.Marshal(payload)
	return hashBytes(data)
}

func buildGraph(revision int, symbols []domain.Symbol, edges []domain.GraphEdge) domain.SymbolGraph {
	sort.Slice(symbols, func(i, j int) bool {
		if symbols[i].File != symbols[j].File {
			return symbols[i].File < symbols[j].File
		}
		return symbols[i].StartLine < symbols[j].StartLine
	})
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		return edges[i].Kind < edges[j].Kind
	})
	payload, _ := json.Marshal(struct {
		Symbols []domain.Symbol    `json:"symbols"`
		Edges   []domain.GraphEdge `json:"edges"`
	}{symbols, edges})
	sum := hashBytes(payload)
	return domain.SymbolGraph{
		Revision: revision, Digest: sum, Symbols: symbols, Edges: edges,
		CreatedAt: time.Now().UTC(),
	}
}
