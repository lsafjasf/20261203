package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"specdiff/internal/mockdata"
	"specdiff/internal/model"
	"specdiff/internal/store"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	catalog, err := mockdata.Load(filepath.Join("..", "..", "mock", "catalog.json"))
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	dataDir := t.TempDir()
	persistence, err := store.New(dataDir, catalog)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	return New(persistence, catalog), dataDir
}

func readJSONFile[T any](t *testing.T, dir, name string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return value
}

func findFieldResult(t *testing.T, result *model.ComparisonResult, key string) model.FieldComparison {
	t.Helper()
	for _, field := range result.Fields {
		if field.Key == key {
			return field
		}
	}
	t.Fatalf("field %s not found", key)
	return model.FieldComparison{}
}
