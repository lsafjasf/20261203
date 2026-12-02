package mock

import "testing"

func TestRowIDUsesSingleColumnPK(t *testing.T) {
	left, right := LoadTables()
	if got := RowID(left, left.Rows[0]); got != "1" {
		t.Fatalf("customers row id should be PK value 1, got %q", got)
	}
	if got := RowID(right, right.Rows[0]); got != "101" {
		t.Fatalf("orders row id should be PK value 101, got %q", got)
	}
	ids := AllRowIDs(right)
	if len(ids) != len(right.Rows) || ids[0] != "101" {
		t.Fatalf("unexpected row ids: %v", ids)
	}
}

func TestRowSetHashStable(t *testing.T) {
	_, right := LoadTables()
	h1 := RowSetHash(AllRowIDs(right))
	h2 := RowSetHash(AllRowIDs(right))
	if h1 != h2 || h1 == "" {
		t.Fatal("row set hash must be stable and non-empty")
	}
}
