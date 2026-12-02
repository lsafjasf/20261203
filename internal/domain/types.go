package domain

import "time"

const SchemaVersion = 1

type FileVersion struct {
	Path    string `json:"path"`
	Version int    `json:"version"`
	Digest  string `json:"digest"`
	Lines   int    `json:"lines"`
}

type Dependency struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Checksum string `json:"checksum"`
	Source   string `json:"source"`
}

type DependencySnapshot struct {
	Digest       string                `json:"digest"`
	Dependencies map[string]Dependency `json:"dependencies"`
}

type Symbol struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	QualifiedName  string   `json:"qualifiedName"`
	Kind           string   `json:"kind"`
	Package        string   `json:"package"`
	Receiver       string   `json:"receiver,omitempty"`
	Signature      string   `json:"signature"`
	File           string   `json:"file"`
	StartLine      int      `json:"startLine"`
	EndLine        int      `json:"endLine"`
	Code           string   `json:"code,omitempty"`
	Doc            string   `json:"doc,omitempty"`
	CodeDigest     string   `json:"codeDigest"`
	ShapeDigest    string   `json:"shapeDigest"`
	Imports        []string `json:"imports,omitempty"`
	DependencyRefs []string `json:"dependencyRefs,omitempty"`
	Anchor         string   `json:"anchor,omitempty"`
}

type GraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

type SymbolGraph struct {
	Revision  int         `json:"revision"`
	Digest    string      `json:"digest"`
	Symbols   []Symbol    `json:"symbols"`
	Edges     []GraphEdge `json:"edges"`
	CreatedAt time.Time   `json:"createdAt"`
}

type Snapshot struct {
	ID           string                 `json:"id"`
	Revision     int                    `json:"revision"`
	CreatedAt    time.Time              `json:"createdAt"`
	Files        map[string]FileVersion `json:"files"`
	Dependencies DependencySnapshot     `json:"dependencies"`
	Graph        SymbolGraph            `json:"graph"`
	Digest       string                 `json:"digest"`
}

type AutoExplanation struct {
	Purpose     string    `json:"purpose"`
	Caveats     []string  `json:"caveats"`
	Generator   string    `json:"generator"`
	GeneratedAt time.Time `json:"generatedAt"`
}

type ManualNote struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Binding struct {
	SymbolID         string      `json:"symbolId"`
	FileVersion      FileVersion `json:"fileVersion"`
	DependencyDigest string      `json:"dependencyDigest"`
	GraphDigest      string      `json:"graphDigest"`
	SymbolDigest     string      `json:"symbolDigest"`
}

type ExplanationVersion struct {
	Number    int             `json:"number"`
	Auto      AutoExplanation `json:"auto"`
	Binding   Binding         `json:"binding"`
	Lines     Span            `json:"lines"`
	Reason    string          `json:"reason"`
	CreatedAt time.Time       `json:"createdAt"`
}

type Span struct {
	File      string `json:"file"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
}

type CacheState struct {
	Key           string    `json:"key"`
	Status        string    `json:"status"`
	GeneratedAt   time.Time `json:"generatedAt,omitempty"`
	InvalidatedAt time.Time `json:"invalidatedAt,omitempty"`
	Reason        string    `json:"reason,omitempty"`
}

type Explanation struct {
	SymbolID    string               `json:"symbolId"`
	Binding     Binding              `json:"binding"`
	Lines       Span                 `json:"lines"`
	Auto        *AutoExplanation     `json:"auto,omitempty"`
	ManualNotes []ManualNote         `json:"manualNotes,omitempty"`
	Status      string               `json:"status"`
	Cache       CacheState           `json:"cache"`
	Version     int                  `json:"version"`
	History     []ExplanationVersion `json:"history,omitempty"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

type ImpactReason struct {
	SymbolID string   `json:"symbolId"`
	Reasons  []string `json:"reasons"`
}

type ImpactResult struct {
	Dependency string         `json:"dependency"`
	From       string         `json:"from"`
	To         string         `json:"to"`
	Affected   []ImpactReason `json:"affected"`
}

type Event struct {
	At      time.Time         `json:"at"`
	Type    string            `json:"type"`
	Message string            `json:"message"`
	Data    map[string]string `json:"data,omitempty"`
}

type State struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Workspace     string                  `json:"workspace"`
	Generation    int64                   `json:"generation"`
	Snapshot      *Snapshot               `json:"snapshot,omitempty"`
	Explanations  map[string]*Explanation `json:"explanations"`
	Overrides     map[string]string       `json:"dependencyOverrides,omitempty"`
	Events        []Event                 `json:"events,omitempty"`
	UpdatedAt     time.Time               `json:"updatedAt"`
}

type SymbolView struct {
	Symbol      Symbol       `json:"symbol"`
	Explanation *Explanation `json:"explanation,omitempty"`
	Callers     []string     `json:"callers,omitempty"`
	Callees     []string     `json:"callees,omitempty"`
}
