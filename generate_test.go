package main

import "testing"

func entry(id, kind string, status EntryStatus) *Entry {
	return &Entry{ID: id, Title: "标题" + id, Kind: kind, Status: status}
}

func TestRegeneratePreservesManualEdits(t *testing.T) {
	d := newDraft()
	entries := []*Entry{entry("A", KindAdded, StatusUnreleased), entry("B", KindFixed, StatusUnreleased)}
	d.regenerate(entries)

	d.Items["A"].Text = "人工改写的内容"
	d.Items["A"].Manual = true
	d.Items["B"].Hidden = true
	d.Order[KindAdded] = []string{"A"}

	d.regenerate(entries)

	if d.Items["A"].Text != "人工改写的内容" {
		t.Fatalf("manual text lost: %q", d.Items["A"].Text)
	}
	if !d.Items["B"].Hidden {
		t.Fatal("hidden flag lost")
	}
}

func TestWithdrawMarksOnlyMatchingItemStale(t *testing.T) {
	d := newDraft()
	entries := []*Entry{entry("A", KindAdded, StatusUnreleased), entry("B", KindAdded, StatusUnreleased)}
	d.regenerate(entries)

	withdrawn := entry("A", KindAdded, StatusWithdrawn)
	d.mergeEntry(withdrawn)

	if !d.Items["A"].Stale || d.Items["A"].StaleReason != "来源已撤回" {
		t.Fatalf("A should be stale: %+v", d.Items["A"])
	}
	if d.Items["B"].Stale {
		t.Fatal("B must not be touched by A's withdrawal")
	}

	reopened := entry("A", KindAdded, StatusUnreleased)
	d.mergeEntry(reopened)
	if d.Items["A"].Stale {
		t.Fatal("reopen should clear stale flag")
	}
}

func TestMissingSourceMarkedStale(t *testing.T) {
	d := newDraft()
	d.regenerate([]*Entry{entry("A", KindAdded, StatusUnreleased)})
	d.regenerate(nil)
	if !d.Items["A"].Stale || d.Items["A"].StaleReason != "来源已删除" {
		t.Fatalf("orphan item should be stale: %+v", d.Items["A"])
	}
}

func TestPublishKeepsHiddenAndStaleInDraft(t *testing.T) {
	d := newDraft()
	entries := []*Entry{
		entry("A", KindAdded, StatusUnreleased),
		entry("B", KindAdded, StatusUnreleased),
		entry("C", KindFixed, StatusUnreleased),
	}
	d.regenerate(entries)
	d.Items["B"].Hidden = true
	d.mergeEntry(entry("C", KindFixed, StatusWithdrawn))

	v := d.publish("v1")
	if len(v.Sections[KindAdded]) != 1 || v.Sections[KindAdded][0].EntryID != "A" {
		t.Fatalf("published sections wrong: %+v", v.Sections)
	}
	if _, ok := d.Items["A"]; ok {
		t.Fatal("published item should leave the draft")
	}
	if _, ok := d.Items["B"]; !ok {
		t.Fatal("hidden item should stay in draft")
	}
	if _, ok := d.Items["C"]; !ok {
		t.Fatal("stale item should stay in draft")
	}
}

func TestVersionImmutable(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	v := &Version{ID: "v1", Sections: map[string][]NoteItem{}}
	if err := s.SaveVersion(v); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveVersion(v); err == nil {
		t.Fatal("rewriting a published version must fail")
	}
}
