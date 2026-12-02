package model

// Column describes one column of a mock table.
type Column struct {
	Name       string `json:"name"`
	DataType   string `json:"dataType"`
	Nullable   bool   `json:"nullable"`
	IsPK       bool   `json:"isPK"`
	Unique     bool   `json:"unique"`
	Duplicated bool   `json:"duplicated,omitempty"` // same name exists on the other side
}

// Table is an in-memory mock table plus its locally sourced metadata.
type Table struct {
	Name         string     `json:"name"`
	Columns      []Column   `json:"columns"`
	Rows         []Row      `json:"rows"`
	SchemaVer    string     `json:"schemaVersion"`
	PKCandidates [][]string `json:"pkCandidates"`
}

// Row maps column name to value; nil means SQL NULL (never matches).
type Row map[string]any

// ColumnIndex is a name -> position lookup.
func (t *Table) ColumnIndex() map[string]int {
	idx := map[string]int{}
	for i, c := range t.Columns {
		idx[c.Name] = i
	}
	return idx
}

// HasColumn reports whether the table declares the column.
func (t *Table) HasColumn(name string) bool {
	for _, c := range t.Columns {
		if c.Name == name {
			return true
		}
	}
	return false
}

// KeyStats summarises uniqueness of a (possibly composite) join key.
type KeyStats struct {
	Columns      []string `json:"columns"`
	TotalRows    int      `json:"totalRows"`
	NullRows     int      `json:"nullRows"`
	DistinctKeys int      `json:"distinctKeys"`
	DupeGroups   int      `json:"duplicateGroups"`
	MaxFanOut    int      `json:"maxFanOut"`
	Unique       bool     `json:"unique"`
}

// Relationship is the inferred cardinality between two tables.
type Relationship struct {
	Cardinality string `json:"cardinality"` // 1:1, 1:N, N:1, N:M, unknown
	LeftUnique  bool   `json:"leftUnique"`
	RightUnique bool   `json:"rightUnique"`
	Conflicted  bool   `json:"conflicted"`
	ConflictMsg string `json:"conflictMsg,omitempty"`
}

// JoinRisk quantifies record loss / duplication for a join type.
type JoinRisk struct {
	JoinType         string   `json:"joinType"` // inner, left, right, full
	LostLeftRows     int      `json:"lostLeftRows"`
	LostRightRows    int      `json:"lostRightRows"`
	LossPctLeft      float64  `json:"lossPctLeft"`
	LossPctRight     float64  `json:"lossPctRight"`
	NullKeyLeftRows  int      `json:"nullKeyLeftRows"`
	NullKeyRightRows int      `json:"nullKeyRightRows"`
	MaxFanOut        int      `json:"maxFanOut"`
	OutputRows       int      `json:"outputRows"`
	Warnings         []string `json:"warnings"`
}

// Suggestion bundles key uniqueness, relationship and risk display data.
type Suggestion struct {
	LeftKey      KeyStats     `json:"leftKey"`
	RightKey     KeyStats     `json:"rightKey"`
	Relationship Relationship `json:"relationship"`
	LeftName     string       `json:"leftName"`
	RightName    string       `json:"rightName"`
	Risks        []JoinRisk   `json:"risks"`
}
