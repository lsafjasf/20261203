// Package gitattr wraps the local git executable. All diff, baseline
// (parent commit) and blob lookups go through the Go 1.24 standard
// library only (os/exec), no third-party dependencies.
package gitattr

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// EmptyTree is the well-known git object id of the empty tree, used as
// the baseline for root commits that have no parent.
const EmptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// Change is one path-level diff entry reported by git.
type Change struct {
	Status  string
	OldPath string
	NewPath string
	Add     int
	Del     int
}

// CommitMeta holds the metadata of one commit.
type CommitMeta struct {
	SHA       string
	Parent    string
	Author    string
	Subject   string
	Committed time.Time
}

func run(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

// IsRepo reports whether path is inside a git working tree.
func IsRepo(repo string) bool {
	_, err := run(repo, "rev-parse", "--git-dir")
	return err == nil
}

// Resolve turns a revision (HEAD, short sha, ref) into a full sha.
func Resolve(repo, rev string) (string, error) {
	out, err := run(repo, "rev-parse", "--verify", rev+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", rev, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// HeadSHA returns the current HEAD commit.
func HeadSHA(repo string) (string, error) {
	return Resolve(repo, "HEAD")
}

// Meta collects author, subject, time and parent of a commit.
func Meta(repo, sha string) (CommitMeta, error) {
	out, err := run(repo, "show", "-s", "-z",
		"--format=%an%x00%aI%x00%P%x00%s", sha)
	if err != nil {
		return CommitMeta{}, err
	}
	fields := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	if len(fields) < 4 {
		return CommitMeta{}, fmt.Errorf("unexpected meta output for %s", sha)
	}
	when, err := time.Parse(time.RFC3339, fields[1])
	if err != nil {
		return CommitMeta{}, fmt.Errorf("parse commit time: %w", err)
	}
	parent := ""
	if parents := strings.Fields(fields[2]); len(parents) > 0 {
		parent = parents[0]
	}
	return CommitMeta{
		SHA:       sha,
		Parent:    parent,
		Author:    fields[0],
		Subject:   fields[3],
		Committed: when,
	}, nil
}

// Diff returns rename-aware changes between baseline and target.
// An empty baseline diffs against the well-known empty tree.
func Diff(repo, baseline, target string) ([]Change, error) {
	base := baseline
	if base == "" {
		base = EmptyTree
	}
	statuses, err := nameStatus(repo, base, target)
	if err != nil {
		return nil, err
	}
	stats, err := numStat(repo, base, target)
	if err != nil {
		return nil, err
	}
	if len(statuses) != len(stats) {
		return nil, fmt.Errorf("diff entry mismatch: %d status vs %d numstat",
			len(statuses), len(stats))
	}
	changes := make([]Change, 0, len(statuses))
	for i, st := range statuses {
		stat := stats[i]
		status := st[0]
		if len(status) > 1 { // e.g. R063, C100
			status = status[:1]
		}
		changes = append(changes, Change{
			Status:  status,
			OldPath: st[1],
			NewPath: st[2],
			Add:     stat.add,
			Del:     stat.del,
		})
	}
	return changes, nil
}

// nameStatus returns [status, oldPath, newPath] triples in git order.
// Rename/copy rows are "R090<TAB>old<TAB>new"; other rows use one path.
func nameStatus(repo, base, target string) ([][3]string, error) {
	out, err := run(repo, "diff", "--find-renames", "--name-status", base, target)
	if err != nil {
		return nil, err
	}
	var rows [][3]string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		row := [3]string{cols[0], "", ""}
		switch cols[0][0] {
		case 'R', 'C':
			row[1], row[2] = cols[1], cols[2]
		case 'A', 'T', 'U':
			row[2] = cols[1]
		default: // M, D and friends
			row[1], row[2] = cols[1], cols[1]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type lineStat struct{ add, del int }

// numStat parses line-oriented numstat output. Rename rows may use the
// brace form "dir/{old => new}" and align 1:1 with name-status order.
func numStat(repo, base, target string) ([]lineStat, error) {
	out, err := run(repo, "diff", "--find-renames", "--numstat", base, target)
	if err != nil {
		return nil, err
	}
	var stats []lineStat
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		cols := strings.SplitN(line, "\t", 3)
		if len(cols) < 3 {
			continue
		}
		stats = append(stats, lineStat{
			add: atoiOrZero(cols[0]),
			del: atoiOrZero(cols[1]),
		})
	}
	return stats, nil
}

func atoiOrZero(value string) int {
	if value == "-" { // binary file
		return 0
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return n
}

// Blob returns the content of a path at a given revision.
func Blob(repo, rev, path string) ([]byte, error) {
	cmd := exec.Command("git", "-C", repo, "cat-file", "-p",
		fmt.Sprintf("%s:%s", rev, path))
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("blob %s:%s: %w", rev, path, err)
	}
	return stdout.Bytes(), nil
}
