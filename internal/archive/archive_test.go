package archive_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"toolconfirm/internal/archive"
)

func TestConcurrentAppendsKeepValidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "archive.json")
	file, err := archive.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	const writers = 16
	const perWriter = 25
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range perWriter {
				rec := archive.Record{
					Kind:           archive.KindPlan,
					At:             time.Now().UTC(),
					ConfirmationID: "c",
					PlanHash:       "h",
					Version:        "v",
					Tool:           "tool",
					ExpiresAt:      time.Now().Add(time.Minute).UTC(),
				}
				if err := file.Append(context.Background(), rec); err != nil {
					t.Errorf("Append: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	records, err := file.Read()
	if err != nil {
		t.Fatalf("Read after concurrent writes: %v", err)
	}
	if len(records) != writers*perWriter {
		t.Fatalf("got %d records, want %d", len(records), writers*perWriter)
	}
}
