package analyzer

import (
	"go/ast"
	"path"
	"sort"

	"example.com/codexplain/internal/domain"
)

type callTarget struct {
	Name       string
	Qualifier  string
	ImportPath string
}

func resolveCalls(workspace *parsedWorkspace) {
	byQualified := make(map[string]string)
	byMethod := make(map[string][]string)
	for _, item := range workspace.Symbols {
		byQualified[item.Symbol.QualifiedName] = item.Symbol.ID
		if item.Symbol.Receiver != "" {
			key := item.Symbol.Package + "." + item.Symbol.Name
			byMethod[key] = append(byMethod[key], item.Symbol.ID)
		}
	}
	edgeSet := make(map[string]domain.GraphEdge)
	for _, item := range workspace.Symbols {
		ast.Inspect(item.Decl.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			target := callName(call.Fun, item.File.Aliases)
			id := resolveCallTarget(item.Symbol, target, byQualified, byMethod)
			if id == "" || id == item.Symbol.ID {
				return true
			}
			edge := domain.GraphEdge{From: item.Symbol.ID, To: id, Kind: "calls"}
			edgeSet[edge.From+"|"+edge.To+"|"+edge.Kind] = edge
			return true
		})
	}
	for _, edge := range edgeSet {
		workspace.Edges = append(workspace.Edges, edge)
	}
	sort.Slice(workspace.Edges, func(i, j int) bool {
		if workspace.Edges[i].From != workspace.Edges[j].From {
			return workspace.Edges[i].From < workspace.Edges[j].From
		}
		return workspace.Edges[i].To < workspace.Edges[j].To
	})
}

func callName(expr ast.Expr, aliases map[string]string) callTarget {
	switch value := expr.(type) {
	case *ast.Ident:
		return callTarget{Name: value.Name}
	case *ast.SelectorExpr:
		ident, ok := value.X.(*ast.Ident)
		if !ok {
			return callTarget{Name: value.Sel.Name}
		}
		if importPath, exists := aliases[ident.Name]; exists {
			return callTarget{Name: value.Sel.Name, ImportPath: importPath}
		}
		return callTarget{Name: value.Sel.Name, Qualifier: ident.Name}
	case *ast.IndexExpr:
		return callName(value.X, aliases)
	}
	return callTarget{}
}

func resolveCallTarget(current domain.Symbol, target callTarget, byQualified map[string]string, byMethod map[string][]string) string {
	if target.Name == "" {
		return ""
	}
	if target.ImportPath != "" {
		key := path.Base(target.ImportPath) + "." + target.Name
		return byQualified[key]
	}
	if direct := byQualified[current.Package+"."+target.Name]; direct != "" {
		return direct
	}
	candidates := byMethod[current.Package+"."+target.Name]
	if len(candidates) == 1 {
		return candidates[0]
	}
	return ""
}
