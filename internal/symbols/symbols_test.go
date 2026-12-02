package symbols

import (
	"testing"

	"codesum/internal/model"
)

func TestParseGoTopLevelSymbols(t *testing.T) {
	src := []byte("package p\n\nconst Answer = 42\n\ntype User struct{ Name string }\n\nfunc Greet(name string) string {\n\treturn name\n}\n")
	syms, lines, err := Parse("p.go", src)
	if err != nil {
		t.Fatal(err)
	}
	if lines != 9 {
		t.Fatalf("lines = %d", lines)
	}
	kinds := map[string]string{}
	for _, sym := range syms {
		kinds[sym.Name] = sym.Kind
	}
	if kinds["Answer"] != "const" || kinds["User"] != "type" || kinds["Greet"] != "func" {
		t.Fatalf("symbol kinds = %+v", kinds)
	}
}

func TestParseNonGoFallsBackToLineCount(t *testing.T) {
	syms, lines, err := Parse("README.md", []byte("# a\n# b\n"))
	if err != nil || syms != nil || lines != 2 {
		t.Fatalf("syms=%v lines=%d err=%v", syms, lines, err)
	}
}

func TestDiffBaselineChanges(t *testing.T) {
	baseline := []model.Symbol{
		{Name: "Keep", Kind: "func"},
		{Name: "Gone", Kind: "func"},
	}
	current := []model.Symbol{
		{Name: "Keep", Kind: "func"},
		{Name: "New", Kind: "type"},
	}
	changes := Diff(baseline, current)
	byName := map[string]string{}
	for _, change := range changes {
		byName[change.Name] = change.Change
	}
	if byName["Gone"] != "removed" || byName["New"] != "added" {
		t.Fatalf("changes = %+v", byName)
	}
	if _, ok := byName["Keep"]; ok {
		t.Fatal("unchanged symbol must not appear in diff")
	}
}
