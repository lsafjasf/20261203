package store

import (
	"errors"
	"testing"

	"tablemerge/internal/join"
	"tablemerge/internal/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return New(t.TempDir())
}

func sampleConfig(t *testing.T, st *Store) model.JoinConfig {
	t.Helper()
	left, right := st.Left(), st.Right()
	return model.JoinConfig{
		ID: "cfg-test", LeftName: left.Name, RightName: right.Name,
		LeftKeys: []string{"id"}, RightKeys: []string{"customer_id"},
		JoinType: "left", Mappings: join.DefaultMappings(left, right),
	}
}

func TestLockAndVerify(t *testing.T) {
	st := newTestStore(t)
	cfg := sampleConfig(t, st)
	if err := st.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.GetConfig(cfg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.LockConfig(loaded); err != nil {
		t.Fatal(err)
	}
	if err := st.VerifyLock(loaded); err != nil {
		t.Fatalf("fresh lock should verify: %v", err)
	}
}

func TestMergeRejectsWithoutLock(t *testing.T) {
	st := newTestStore(t)
	cfg := sampleConfig(t, st)
	if err := st.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, _ := st.GetConfig(cfg.ID)
	if _, err := st.CommitMerge(loaded, []string{"x"}, nil); !errors.Is(err, ErrLockMissing) {
		t.Fatalf("expected ErrLockMissing, got %v", err)
	}
}

func TestMergeFailsAfterSchemaDrift(t *testing.T) {
	st := newTestStore(t)
	cfg := sampleConfig(t, st)
	_ = st.SaveConfig(cfg)
	loaded, _ := st.GetConfig(cfg.ID)
	if err := st.LockConfig(loaded); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.DriftSchema("orders"); !ok {
		t.Fatal("drift failed")
	}
	if err := st.VerifyLock(loaded); !errors.Is(err, ErrSchemaChanged) {
		t.Fatalf("expected ErrSchemaChanged after drift, got %v", err)
	}
}

func TestMergeAndRollback(t *testing.T) {
	st := newTestStore(t)
	cfg := sampleConfig(t, st)
	_ = st.SaveConfig(cfg)
	loaded, _ := st.GetConfig(cfg.ID)
	if err := st.LockConfig(loaded); err != nil {
		t.Fatal(err)
	}

	first := []model.Row{{"x": "first"}}
	rb, err := st.CommitMerge(loaded, []string{"x"}, first)
	if err != nil {
		t.Fatal(err)
	}
	if len(rb.MergedRows) != 0 {
		t.Fatal("first merge rollback point should hold an empty snapshot")
	}

	second := []model.Row{{"x": "second"}}
	loaded, _ = st.GetConfig(cfg.ID)
	if _, err := st.CommitMerge(loaded, []string{"x"}, second); err != nil {
		t.Fatal(err)
	}
	state, _ := st.LoadMerge()
	if state.Rows[0]["x"] != "second" {
		t.Fatalf("second merge not persisted: %+v", state.Rows)
	}

	if _, err := st.Rollback(); err != nil {
		t.Fatal(err)
	}
	state, _ = st.LoadMerge()
	if state.Rows[0]["x"] != "first" {
		t.Fatalf("rollback did not restore first snapshot: %+v", state.Rows)
	}

	// The rollback point is one-shot: a second rollback is rejected and
	// the restored first snapshot stays untouched.
	if _, err := st.Rollback(); err == nil {
		t.Fatal("expected one-shot rollback point error")
	}
	state, _ = st.LoadMerge()
	if state == nil || state.Rows[0]["x"] != "first" || state.Rollback == nil || !state.Rollback.Replayed {
		t.Fatalf("restored snapshot must remain with consumed rollback point: %+v", state)
	}
}
