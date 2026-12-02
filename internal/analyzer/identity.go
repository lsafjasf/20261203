package analyzer

import (
	"bytes"
	"fmt"
	"hash/fnv"

	"codesum/internal/gitattr"
	"codesum/internal/model"
)

// splitThreshold is the minimum Jaccard line overlap between a removed
// file and a newly added file for the new file to be treated as a
// split child of the removed identity.
const splitThreshold = 0.35

type plan struct {
	change      gitattr.Change
	record      *model.FileRecord
	fileID      string
	originID    string
	splitOrigin *model.FileRecord
}

// buildPlans resolves the stable identity of every changed path.
// Renames keep their original id; split children carry an OriginID
// pointing at the identity they were derived from.
func (a *Analyzer) buildPlans(state *model.State, changes []gitattr.Change, baseline string) ([]plan, error) {
	// originPaths are the paths that disappear on the left side of the
	// diff (explicit deletes plus the old side of git-detected renames).
	originPaths := map[string]bool{}
	for _, change := range changes {
		switch change.Status {
		case "D", "R":
			originPaths[change.OldPath] = true
		}
	}
	originBlobs := map[string][][]byte{}
	for path := range originPaths {
		blob, err := gitattr.Blob(a.repo, a.parentForBlob(), path)
		if err != nil {
			continue
		}
		originBlobs[path] = splitLines(blob)
	}

	// A rename is actually a split when at least one other added file is
	// also derived from the same origin. Such renames are downgraded to
	// additions so every child gets a fresh id referencing the origin.
	downgraded := map[string]bool{}
	for _, rename := range changes {
		if rename.Status != "R" {
			continue
		}
		for _, added := range changes {
			if added.Status != "A" {
				continue
			}
			origin := a.matchOrigin(added.NewPath, originBlobs)
			if origin == rename.OldPath {
				downgraded[rename.NewPath] = true
				break
			}
		}
	}

	plans := make([]plan, 0, len(changes))
	for _, change := range changes {
		entry := plan{change: change}
		switch {
		case change.Status == "R" && !downgraded[change.NewPath]:
			entry.record = state.Files[state.PathIndex[change.OldPath]]
			if entry.record != nil {
				entry.fileID = entry.record.ID
			} else {
				entry.fileID = a.newFileID(state, change.NewPath)
			}
		case change.Status == "R":
			entry.originID = state.PathIndex[change.OldPath]
			entry.fileID = a.newFileID(state, change.NewPath)
		case change.Status == "M" || change.Status == "T":
			entry.record = state.Files[state.PathIndex[change.NewPath]]
			if entry.record != nil {
				entry.fileID = entry.record.ID
			} else {
				entry.fileID = a.newFileID(state, change.NewPath)
			}
		case change.Status == "D":
			entry.record = state.Files[state.PathIndex[change.OldPath]]
			if entry.record != nil {
				entry.fileID = entry.record.ID
			}
		case change.Status == "A":
			if origin := a.matchOrigin(change.NewPath, originBlobs); origin != "" {
				entry.originID = state.PathIndex[origin]
			}
			entry.fileID = a.newFileID(state, change.NewPath)
		default:
			entry.record = state.Files[state.PathIndex[change.NewPath]]
			if entry.record != nil {
				entry.fileID = entry.record.ID
			} else {
				entry.fileID = a.newFileID(state, change.NewPath)
			}
		}
		plans = append(plans, entry)
	}
	return plans, nil
}

// matchOrigin returns the removed path whose blob most overlaps the
// target blob of path, or "" when no origin reaches the threshold.
func (a *Analyzer) matchOrigin(path string, originBlobs map[string][][]byte) string {
	if len(originBlobs) == 0 {
		return ""
	}
	blob, err := gitattr.Blob(a.repo, a.targetSHA, path)
	if err != nil {
		return ""
	}
	current := splitLines(blob)
	best := splitThreshold
	bestPath := ""
	for oldPath, oldLines := range originBlobs {
		if score := jaccard(oldLines, current); score >= best {
			best = score
			bestPath = oldPath
		}
	}
	return bestPath
}

// newFileID derives a deterministic id from the path's first appearance
// and disambiguates hash collisions within the current state.
func (a *Analyzer) newFileID(state *model.State, path string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(path))
	base := fmt.Sprintf("f%08x", h.Sum32())
	candidate := base
	for suffix := 2; ; suffix++ {
		taken := false
		for _, record := range state.Files {
			if record.ID == candidate {
				taken = true
				break
			}
		}
		if !taken {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, suffix)
	}
}

func splitLines(data []byte) [][]byte {
	return bytes.Split(data, []byte("\n"))
}

// parentForBlob returns the revision holding removed files (the left
// side of the diff), using the empty tree for root commits.
func (a *Analyzer) parentForBlob() string {
	if a.baseline != "" {
		return a.baseline
	}
	return gitattr.EmptyTree
}

func jaccard(a, b [][]byte) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	left := map[string]struct{}{}
	for _, line := range a {
		if len(bytes.TrimSpace(line)) > 0 {
			left[string(line)] = struct{}{}
		}
	}
	right := map[string]struct{}{}
	for _, line := range b {
		if len(bytes.TrimSpace(line)) > 0 {
			right[string(line)] = struct{}{}
		}
	}
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	intersection := 0
	for line := range left {
		if _, ok := right[line]; ok {
			intersection++
		}
	}
	union := len(left) + len(right) - intersection
	return float64(intersection) / float64(union)
}
