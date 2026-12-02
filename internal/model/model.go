// Package model defines the JSON document types shared by the store,
// analyzer and web layers.
package model

import "time"

// State is the single source of truth for commit history and file
// mapping. It is persisted to state.json.
type State struct {
	RepoPath      string                   `json:"repoPath"`
	Files         map[string]*FileRecord   `json:"files"`
	PathIndex     map[string]string        `json:"pathIndex"`
	Commits       map[string]*CommitRecord `json:"commits"`
	Order         []string                 `json:"commitOrder"`
	SummaryCount  int                      `json:"summaryCount"`
	AnalyzeCount  int                      `json:"analyzeCount"`
	DuplicateHits int                      `json:"duplicateHits"`
	UpdatedAt     time.Time                `json:"updatedAt"`
}

// FileRecord is the stable mapping between a repository path and the
// identity that survives renames and splits.
type FileRecord struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	OriginID    string `json:"originId,omitempty"`
	Status      string `json:"status"`
	FirstSeen   string `json:"firstSeen"`
	LastSeen    string `json:"lastSeen"`
	RenamedFrom string `json:"renamedFrom,omitempty"`
	SummaryID   string `json:"summaryId"`
	Revisions   int    `json:"revisions"`
}

// CommitRecord captures one analyzed commit and its baseline (parent).
type CommitRecord struct {
	SHA         string        `json:"sha"`
	ShortSHA    string        `json:"shortSha"`
	Parent      string        `json:"parent,omitempty"`
	Baseline    string        `json:"baseline,omitempty"`
	Author      string        `json:"author"`
	Subject     string        `json:"subject"`
	CommittedAt time.Time     `json:"committedAt"`
	AnalyzedAt  time.Time     `json:"analyzedAt"`
	Diffs       []DiffEntry   `json:"diffs"`
	Failures    []FileFailure `json:"failures,omitempty"`
	Duplicate   bool          `json:"duplicate,omitempty"`
}

// DiffEntry describes how one path changed relative to the baseline.
type DiffEntry struct {
	Path       string `json:"path"`
	OldPath    string `json:"oldPath,omitempty"`
	FileID     string `json:"fileId"`
	ChangeType string `json:"changeType"`
	Additions  int    `json:"additions"`
	Deletions  int    `json:"deletions"`
}

// FileFailure records a per-file analysis error without discarding any
// already completed result.
type FileFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// FileSummary is persisted as one JSON document per stable file id.
type FileSummary struct {
	FileID        string         `json:"fileId"`
	Path          string         `json:"path"`
	Revisions     int            `json:"revisions"`
	Language      string         `json:"language"`
	LineCount     int            `json:"lineCount"`
	LastCommit    string         `json:"lastCommit"`
	Symbols       []Symbol       `json:"symbols"`
	SymbolChanges []SymbolChange `json:"symbolChanges,omitempty"`
	Mock          MockInsight    `json:"mock"`
	GeneratedAt   time.Time      `json:"generatedAt"`
}

// Symbol describes a top-level declaration.
type Symbol struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Sig  string `json:"sig,omitempty"`
	Line int    `json:"line"`
}

// SymbolChange tracks a symbol against the baseline version.
type SymbolChange struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Change string `json:"change"`
}

// MockInsight is generated entirely by the local deterministic mock.
type MockInsight struct {
	Purpose         string   `json:"purpose"`
	AffectedModules []string `json:"affectedModules"`
	Source          string   `json:"source"`
}

// Review stores human confirmation paragraphs and comments for a file.
type Review struct {
	FileID     string    `json:"fileId"`
	Confirmed  bool      `json:"confirmed"`
	Paragraphs []string  `json:"paragraphs"`
	Comments   []Comment `json:"comments"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Comment is one human note attached to a file.
type Comment struct {
	Text      string    `json:"text"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReviewFile is the JSON document persisted to reviews.json.
type ReviewFile struct {
	Reviews   map[string]*Review `json:"reviews"`
	UpdatedAt time.Time          `json:"updatedAt"`
}
