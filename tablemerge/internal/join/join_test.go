package join

import (
	"testing"

	"tablemerge/internal/mock"
)

func TestKeyStatsUniquenessAndNulls(t *testing.T) {
	left, right := mock.LoadTables()

	lk := KeyStats(left, []string{"id"})
	if !lk.Unique || lk.DistinctKeys != 4 || lk.NullRows != 0 {
		t.Fatalf("customers.id should be unique with 4 keys, got %+v", lk)
	}

	rk := KeyStats(right, []string{"customer_id"})
	if rk.Unique {
		t.Fatalf("orders.customer_id must be non-unique (1:N fan-out)")
	}
	if rk.NullRows != 1 || rk.DupeGroups != 1 || rk.MaxFanOut != 2 {
		t.Fatalf("unexpected customer_id stats: %+v", rk)
	}
}

func TestRelationshipOneToMany(t *testing.T) {
	left, right := mock.LoadTables()
	rel := InferRelationship(left, right, []string{"id"}, []string{"customer_id"})
	if rel.Cardinality != "1:N" || rel.Conflicted {
		t.Fatalf("expected 1:N without conflict, got %+v", rel)
	}
}

func TestRelationshipPKConflict(t *testing.T) {
	left, right := mock.LoadTables()
	// orders.id is a declared PK candidate; using a duplicated key on
	// customers side where id is PK but values get duplicated via rows is
	// not possible here, so simulate conflict on the right with id after
	// duplicating a row manually.
	right.Rows = append(right.Rows, right.Rows[0])
	rel := InferRelationship(left, right, []string{"id"}, []string{"id"})
	if !rel.Conflicted {
		t.Fatalf("expected conflict when declared PK has duplicate rows")
	}
}

func TestInnerJoinLossAndFanOut(t *testing.T) {
	left, right := mock.LoadTables()
	sug := Analyze(left, right, []string{"id"}, []string{"customer_id"})
	for _, r := range sug.Risks {
		if r.JoinType == "inner" {
			// customers id 4 unmatched (1 lost), orders: NULL key row +
			// customer_id=9 row unmatched (2 lost), 4 matched pair rows.
			if r.LostLeftRows != 1 || r.LostRightRows != 2 || r.OutputRows != 4 {
				t.Fatalf("unexpected inner risk: %+v", r)
			}
			if r.MaxFanOut != 2 {
				t.Fatalf("expected fan-out 2, got %d", r.MaxFanOut)
			}
			if len(r.Warnings) == 0 {
				t.Fatal("expected risk warnings for nulls/fan-out/loss")
			}
			return
		}
	}
	t.Fatal("inner join risk missing")
}

func TestFullJoinPreservesAllRows(t *testing.T) {
	left, right := mock.LoadTables()
	sug := Analyze(left, right, []string{"id"}, []string{"customer_id"})
	for _, r := range sug.Risks {
		if r.JoinType == "full" {
			if r.LostLeftRows != 0 || r.LostRightRows != 0 {
				t.Fatalf("full outer join must not lose rows: %+v", r)
			}
			// 4 matched + 1 unmatched customer + 2 unmatched/null orders
			if r.OutputRows != 7 {
				t.Fatalf("expected 7 full-join output rows, got %d", r.OutputRows)
			}
			return
		}
	}
	t.Fatal("full join risk missing")
}
