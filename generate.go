package main

import (
	"fmt"
	"sort"
	"time"
)

// mockGenerate is a local, deterministic mock that turns a source entry
// into a release-note line. It stands in for a real LLM/summary service.
func mockGenerate(e *Entry) string {
	switch e.Kind {
	case KindAdded:
		return fmt.Sprintf("新增：%s。", e.Title)
	case KindChanged:
		return fmt.Sprintf("调整：%s。", e.Title)
	case KindFixed:
		return fmt.Sprintf("修复：%s。", e.Title)
	default:
		return e.Title
	}
}

func staleReason(status EntryStatus) string {
	switch status {
	case StatusWithdrawn:
		return "来源已撤回"
	case StatusRolledBack:
		return "来源已回滚"
	}
	return ""
}

func newDraft() *Draft {
	return &Draft{
		Version: "v1",
		Order:   map[string][]string{KindAdded: {}, KindChanged: {}, KindFixed: {}},
		Items:   map[string]*NoteItem{},
	}
}

// mergeEntry updates (or creates) the single draft item linked to e.
// It never touches other items, so withdrawing or reopening a source
// only rewrites its own section entry.
func (d *Draft) mergeEntry(e *Entry) {
	item, ok := d.Items[e.ID]
	if !ok {
		if e.Status != StatusUnreleased {
			return
		}
		text := mockGenerate(e)
		item = &NoteItem{EntryID: e.ID, Kind: e.Kind, Text: text, Generated: text}
		d.Items[e.ID] = item
		d.Order[e.Kind] = append(d.Order[e.Kind], e.ID)
		return
	}
	item.Generated = mockGenerate(e)
	if !item.Manual {
		item.Text = item.Generated
	}
	if reason := staleReason(e.Status); reason != "" {
		item.Stale = true
		item.StaleReason = reason
	} else if e.Status == StatusUnreleased {
		item.Stale = false
		item.StaleReason = ""
	}
}

// regenerate rebuilds the draft from the current entries while keeping
// manual edits, hidden flags and manual ordering intact. Entries that
// vanished from the source are kept but explicitly marked stale.
func (d *Draft) regenerate(entries []*Entry) {
	seen := map[string]bool{}
	for _, e := range entries {
		seen[e.ID] = true
		d.mergeEntry(e)
	}
	for id, item := range d.Items {
		if !seen[id] && !item.Stale {
			item.Stale = true
			item.StaleReason = "来源已删除"
		}
	}
	for kind := range d.Order {
		d.Order[kind] = pruneOrder(d.Order[kind], d.Items)
	}
}

func pruneOrder(ids []string, items map[string]*NoteItem) []string {
	out := ids[:0]
	for _, id := range ids {
		if _, ok := items[id]; ok {
			out = append(out, id)
		}
	}
	return out
}

// sections renders the draft into ordered kind sections for display.
func (d *Draft) sections() map[string][]*NoteItem {
	sections := map[string][]*NoteItem{}
	for _, kind := range kindOrder {
		ids := d.Order[kind]
		for _, id := range ids {
			if item, ok := d.Items[id]; ok {
				sections[kind] = append(sections[kind], item)
			}
		}
	}
	return sections
}

// publish snapshots the visible items into an immutable version and
// clears them from the draft. Hidden and stale items stay in the draft.
func (d *Draft) publish(versionID string) *Version {
	v := &Version{
		ID:          versionID,
		PublishedAt: time.Now().UTC(),
		Sections:    map[string][]NoteItem{},
	}
	for _, kind := range kindOrder {
		remaining := []string{}
		for _, id := range d.Order[kind] {
			item := d.Items[id]
			if item == nil {
				continue
			}
			if item.Hidden || item.Stale {
				remaining = append(remaining, id)
				continue
			}
			v.Sections[kind] = append(v.Sections[kind], *item)
			delete(d.Items, id)
		}
		d.Order[kind] = remaining
	}
	return v
}

// nextVersionID derives the next version id from existing ones.
func nextVersionID(versions []*Version) string {
	max := 0
	for _, v := range versions {
		var n int
		if _, err := fmt.Sscanf(v.ID, "v%d", &n); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("v%d", max+1)
}

// sortedItems flattens sections for JSON responses in a stable order.
func sortedItems(d *Draft) []*NoteItem {
	var out []*NoteItem
	for _, kind := range kindOrder {
		out = append(out, d.sections()[kind]...)
	}
	if len(out) == 0 {
		for _, item := range d.Items {
			out = append(out, item)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].EntryID < out[j].EntryID })
	}
	return out
}
