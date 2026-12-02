// Package symbols extracts top-level declarations with the Go standard
// library parser. Non-Go files fall back to language and line metrics.
package symbols

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"codesum/internal/model"
)

// Parse extracts top-level symbols and counts lines.
func Parse(path string, src []byte) ([]model.Symbol, int, error) {
	lines := bytes.Count(src, []byte("\n"))
	if len(src) > 0 && !bytes.HasSuffix(src, []byte("\n")) {
		lines++
	}
	if filepath.Ext(path) != ".go" {
		return nil, lines, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, lines, err
	}
	var syms []model.Symbol
	for _, decl := range file.Decls {
		switch node := decl.(type) {
		case *ast.FuncDecl:
			if node.Name == nil || node.Recv != nil {
				continue
			}
			syms = append(syms, model.Symbol{
				Name: node.Name.Name,
				Kind: "func",
				Sig:  signature(node, fset),
				Line: fset.Position(node.Pos()).Line,
			})
		case *ast.GenDecl:
			syms = append(syms, genSymbols(node, fset)...)
		}
	}
	return syms, lines, nil
}

func genSymbols(node *ast.GenDecl, fset *token.FileSet) []model.Symbol {
	kind := strings.ToLower(node.Tok.String())
	if kind != "type" && kind != "var" && kind != "const" {
		return nil
	}
	var out []model.Symbol
	for _, spec := range node.Specs {
		switch item := spec.(type) {
		case *ast.TypeSpec:
			out = append(out, model.Symbol{
				Name: item.Name.Name,
				Kind: kind,
				Line: fset.Position(item.Pos()).Line,
			})
		case *ast.ValueSpec:
			for _, name := range item.Names {
				out = append(out, model.Symbol{
					Name: name.Name,
					Kind: kind,
					Line: fset.Position(name.Pos()).Line,
				})
			}
		}
	}
	return out
}

func signature(fn *ast.FuncDecl, fset *token.FileSet) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, fn.Type); err != nil {
		return ""
	}
	return fn.Name.Name + strings.TrimPrefix(buf.String(), "func")
}

// Diff compares current symbols against a baseline set by name+kind.
func Diff(baseline, current []model.Symbol) []model.SymbolChange {
	base := make(map[string]model.Symbol, len(baseline))
	for _, sym := range baseline {
		base[sym.Kind+":"+sym.Name] = sym
	}
	seen := make(map[string]bool, len(current))
	var changes []model.SymbolChange
	for _, sym := range current {
		key := sym.Kind + ":" + sym.Name
		seen[key] = true
		old, ok := base[key]
		switch {
		case !ok:
			changes = append(changes, model.SymbolChange{Name: sym.Name, Kind: sym.Kind, Change: "added"})
		case old.Sig != sym.Sig:
			changes = append(changes, model.SymbolChange{Name: sym.Name, Kind: sym.Kind, Change: "modified"})
		}
	}
	for key, sym := range base {
		if !seen[key] {
			changes = append(changes, model.SymbolChange{Name: sym.Name, Kind: sym.Kind, Change: "removed"})
		}
	}
	return changes
}

// Language maps an extension to a stable language label.
func Language(path string) string {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".go":
		return "Go"
	case ".js", ".mjs", ".cjs":
		return "JavaScript"
	case ".ts":
		return "TypeScript"
	case ".html", ".htm":
		return "HTML"
	case ".css":
		return "CSS"
	case ".json":
		return "JSON"
	case ".md":
		return "Markdown"
	case ".py":
		return "Python"
	case "":
		return "unknown"
	default:
		return strings.TrimPrefix(ext, ".")
	}
}
