package gateway

import (
	"path/filepath"
	"testing"

	"modelgateway/internal/model"
)

func sampleRecord(id string) *model.Record {
	return &model.Record{
		Request: model.Request{ID: id, Version: "v1", Scenario: "upstream"},
		Attempts: []model.Attempt{
			{Seq: 1, Classification: model.Classification{
				Category: model.CategoryUpstream, RetrySafe: model.RetrySafe,
			}},
		},
		DegradationChain: []model.ChainLink{{Seq: 1, Category: model.CategoryUpstream, Action: "stop"}},
		FinalCategory:    model.CategoryUpstream,
		RetrySafety:      model.RetrySafe,
		Disposition:      model.DispositionManual,
		NeedsManual:      true,
	}
}

func TestWriteAndReadRecord(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	path, err := store.WriteRecord(sampleRecord("req-abc"))
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if filepath.Base(path) != "req-abc.json" {
		t.Fatalf("unexpected record file %s", path)
	}

	loaded, err := store.ReadRecord("req-abc")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if loaded.FinalCategory != model.CategoryUpstream || loaded.Request.ID != "req-abc" {
		t.Fatalf("loaded record mismatch: %+v", loaded)
	}

	paths, err := store.ListRecords()
	if err != nil || len(paths) != 1 {
		t.Fatalf("list = %v err=%v", paths, err)
	}
}

func TestManualQueueLifecycle(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	item := model.ManualItem{
		RequestID:   "req-manual",
		Category:    model.CategoryUnknown,
		RetrySafety: model.RetryUnsafe,
		Reason:      "无法归类",
		Disposition: model.DispositionManual,
		RecordFile:  "req-manual.json",
		QueuedAt:    timeNow(),
	}
	if err := store.EnqueueManual(item); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	items, err := store.ListManual()
	if err != nil || len(items) != 1 || items[0].Resolved {
		t.Fatalf("queue = %+v err=%v", items, err)
	}

	resolved, err := store.ResolveManual("req-manual", "已人工核对")
	if err != nil || !resolved.Resolved || resolved.ResolvedNote != "已人工核对" {
		t.Fatalf("resolve = %+v err=%v", resolved, err)
	}

	items, _ = store.ListManual()
	if !items[0].Resolved || items[0].ResolvedAt == nil {
		t.Fatalf("resolved state not persisted: %+v", items[0])
	}
}

func TestManualQueueIsDedupedPerRequest(t *testing.T) {
	store, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	item := model.ManualItem{RequestID: "req-x", Category: model.CategoryParameter}
	_ = store.EnqueueManual(item)
	_ = store.EnqueueManual(item)

	items, _ := store.ListManual()
	if len(items) != 1 {
		t.Fatalf("expected one queue item, got %d", len(items))
	}
}
