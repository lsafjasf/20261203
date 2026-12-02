package service_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/codexplain/internal/domain"
	"example.com/codexplain/internal/service"
)

func writeWorkspace(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return root
}

func openService(t *testing.T, root string) *service.Service {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	svc, err := service.Open(root, statePath)
	if err != nil {
		t.Fatalf("open service: %v", err)
	}
	return svc
}

func symbolByName(t *testing.T, dashboard *service.Dashboard, name string) domain.SymbolView {
	t.Helper()
	for _, item := range dashboard.Symbols {
		if item.Symbol.Name == name {
			return item
		}
	}
	t.Fatalf("symbol %q not found", name)
	return domain.SymbolView{}
}

func generateAll(t *testing.T, svc *service.Service) {
	t.Helper()
	for _, item := range svc.Dashboard().Symbols {
		if _, _, err := svc.Generate(item.Symbol.ID, false, "test baseline"); err != nil {
			t.Fatalf("generate %s: %v", item.Symbol.Name, err)
		}
	}
}

func statusOf(item domain.SymbolView) string {
	if item.Explanation == nil {
		return "missing"
	}
	return item.Explanation.Status
}

func TestDependencyUpgradeMarksOnlyBoundExplanations(t *testing.T) {
	root := writeWorkspace(t, map[string]string{
		"go.mod": `module example.com/app

go 1.24

require example.com/dep v1.0.0
`,
		"main.go": `package app

import "example.com/dep"

func UsesDep() int {
	return dep.Value() + 1
}

func Caller() int {
	return UsesDep()
}

func NoDep() int {
	return 42
}
`,
	})
	svc := openService(t, root)
	generateAll(t, svc)
	usesDep := symbolByName(t, svc.Dashboard(), "UsesDep")
	if _, err := svc.AddManualNote(usesDep.Symbol.ID, "人工说明：依赖升级后必须复核 Value 的错误契约。", "reviewer"); err != nil {
		t.Fatalf("add note: %v", err)
	}

	result, err := svc.UpgradeDependency("example.com/dep", "v1.1.0")
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if result.From != "v1.0.0" || result.To != "v1.1.0" {
		t.Fatalf("unexpected dependency transition: %+v", result)
	}
	dashboard := svc.Dashboard()
	if statusOf(symbolByName(t, dashboard, "UsesDep")) != "stale" {
		t.Fatal("direct dependency user should be stale")
	}
	if statusOf(symbolByName(t, dashboard, "Caller")) != "stale" {
		t.Fatal("caller of dependency user should be stale")
	}
	if statusOf(symbolByName(t, dashboard, "NoDep")) != "fresh" {
		t.Fatal("unrelated explanation should remain fresh")
	}
	upgraded := symbolByName(t, dashboard, "UsesDep")
	if upgraded.Explanation == nil || len(upgraded.Explanation.ManualNotes) != 1 {
		t.Fatal("manual note must survive reindex")
	}
	if upgraded.Explanation.Version != 1 || len(upgraded.Explanation.History) != 0 {
		t.Fatal("dependency change must not silently overwrite the old explanation")
	}

	if _, err := svc.RegenerateAffected(); err != nil {
		t.Fatalf("regenerate affected: %v", err)
	}
	dashboard = svc.Dashboard()
	for _, name := range []string{"UsesDep", "Caller", "NoDep"} {
		if statusOf(symbolByName(t, dashboard, name)) != "fresh" {
			t.Fatalf("%s should be fresh after affected regeneration", name)
		}
	}
	if len(symbolByName(t, dashboard, "UsesDep").Explanation.ManualNotes) != 1 {
		t.Fatal("regeneration overwrote manual notes")
	}
}

func TestRenameAndMovePreserveSymbolID(t *testing.T) {
	root := writeWorkspace(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.24\n",
		"pkg/a.go": `package pkg

// Alpha doubles its input.
func Alpha(v int) int {
	return v * 2
}

func Untouched() string {
	return "ok"
}
`,
	})
	svc := openService(t, root)
	generateAll(t, svc)
	alpha := symbolByName(t, svc.Dashboard(), "Alpha")
	oldID := alpha.Symbol.ID
	oldLines := alpha.Explanation.Lines
	if _, err := svc.AddManualNote(oldID, "人工说明：保留这个符号的业务注释。", "reviewer"); err != nil {
		t.Fatalf("add note: %v", err)
	}

	newSource := `package pkg

// Beta doubles its input.
func Beta(v int) int {
	return v * 2
}

func Untouched() string {
	return "ok"
}
`
	if err := os.MkdirAll(filepath.Join(root, "renamed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "renamed", "b.go"), []byte(newSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "pkg", "a.go")); err != nil {
		t.Fatal(err)
	}

	rebuild, err := svc.Reindex()
	if err != nil {
		t.Fatalf("reindex after move: %v", err)
	}
	if len(rebuild.Affected) == 0 {
		t.Fatal("moved symbol should be marked as affected")
	}
	beta := symbolByName(t, svc.Dashboard(), "Beta")
	if beta.Symbol.ID != oldID {
		t.Fatalf("stable symbol ID changed: %s -> %s", oldID, beta.Symbol.ID)
	}
	if beta.Explanation == nil || beta.Explanation.Status != "stale" {
		t.Fatal("moved symbol explanation should be stale, not regenerated automatically")
	}
	if beta.Explanation.Lines.File != oldLines.File {
		t.Fatal("old explanation line binding was overwritten before regeneration")
	}

	regenerated, _, err := svc.Generate(oldID, false, "rename and move")
	if err != nil {
		t.Fatalf("regenerate moved symbol: %v", err)
	}
	if regenerated.Lines.File != "renamed/b.go" {
		t.Fatalf("new binding has wrong file: %+v", regenerated.Lines)
	}
	if len(regenerated.ManualNotes) != 1 {
		t.Fatal("manual note was lost across rename and move")
	}
	if len(regenerated.History) == 0 {
		t.Fatal("old explanation and line numbers should be retained in history")
	}
	previous := regenerated.History[len(regenerated.History)-1]
	if previous.Lines.File != "pkg/a.go" || previous.Lines.StartLine != oldLines.StartLine {
		t.Fatalf("history did not retain old line binding: %+v", previous.Lines)
	}
	if previous.Binding.FileVersion.Path != "pkg/a.go" {
		t.Fatal("history did not retain old file version binding")
	}
}

func TestRollbackInvalidatesCache(t *testing.T) {
	root := writeWorkspace(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.24\n",
		"main.go": `package app

func Total(v int) int {
	return v + 1
}
`,
	})
	svc := openService(t, root)
	generateAll(t, svc)
	symbol := symbolByName(t, svc.Dashboard(), "Total")
	if _, hit, err := svc.Generate(symbol.Symbol.ID, true, "second version"); err != nil || hit {
		t.Fatalf("force generation failed or hit cache: hit=%v err=%v", hit, err)
	}
	explanation, err := svc.Rollback(symbol.Symbol.ID)
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if explanation.Status != "invalidated" || explanation.Cache.Status != "invalidated" {
		t.Fatalf("rollback must invalidate cache: %+v", explanation.Cache)
	}
	if explanation.Cache.InvalidatedAt.IsZero() {
		t.Fatal("rollback invalidation timestamp is missing")
	}

	if _, hit, err := svc.Generate(symbol.Symbol.ID, false, "after rollback"); err != nil || hit {
		t.Fatalf("rollback cache must not be reused: hit=%v err=%v", hit, err)
	}
	fresh := svc.StateJSON().Explanations[symbol.Symbol.ID]
	if fresh == nil || fresh.Cache.Status != "fresh" {
		t.Fatal("explanation should be fresh after regeneration")
	}
}

func TestStateJSONContainsHistoryLinesAndCache(t *testing.T) {
	root := writeWorkspace(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.24\n",
		"main.go": `package app

func Lookup(id string) string {
	if id == "" {
		return "missing"
	}
	return strings.ToUpper(id)
}
`,
	})
	svc := openService(t, root)
	generateAll(t, svc)
	symbol := symbolByName(t, svc.Dashboard(), "Lookup")
	if _, _, err := svc.Generate(symbol.Symbol.ID, true, "force history"); err != nil {
		t.Fatal(err)
	}
	state := svc.StateJSON()
	explanation := state.Explanations[symbol.Symbol.ID]
	if explanation == nil {
		t.Fatal("state has no explanation")
	}
	if explanation.Cache.Status != "fresh" || explanation.Cache.Key == "" {
		t.Fatal("cache status/key missing from JSON state")
	}
	if len(explanation.History) == 0 || explanation.History[0].Lines.StartLine == 0 {
		t.Fatal("old explanation line numbers missing from JSON state")
	}
	if !strings.Contains(explanation.History[0].Auto.Purpose, "Lookup") {
		t.Fatal("old explanation text missing from JSON state")
	}
}
