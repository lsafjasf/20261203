package scenarios

import "testing"

func TestCatalogBindsSafetyFromCallback(t *testing.T) {
	catalog := Catalog(func(category string) string {
		if category == "ok" || category == "rate_limit" || category == "timeout" || category == "upstream" {
			return "retry_safe"
		}
		return "retry_unsafe"
	})

	if len(catalog) != len(Names()) {
		t.Fatalf("catalog length = %d, names = %d", len(catalog), len(Names()))
	}
	for _, item := range catalog {
		if item.RetrySafe != "retry_safe" && item.RetrySafe != "retry_unsafe" {
			t.Fatalf("scenario %s bound to invalid safety %q", item.Name, item.RetrySafe)
		}
		if !Exists(item.Name) {
			t.Fatalf("catalog item %s missing from Names()", item.Name)
		}
	}
	if Exists("definitely-not-a-scenario") {
		t.Fatal("Exists must reject unknown scenario names")
	}
}
