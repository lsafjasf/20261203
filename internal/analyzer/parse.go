package analyzer

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"example.com/codexplain/internal/domain"
)

type parsedFile struct {
	Path    string
	Digest  string
	Lines   int
	Source  []byte
	AST     *ast.File
	Imports []string
	Aliases map[string]string
	Symbols []*parsedSymbol
}

type parsedSymbol struct {
	Symbol domain.Symbol
	Decl   *ast.FuncDecl
	File   *parsedFile
}

type parsedWorkspace struct {
	Root    string
	Files   []*parsedFile
	Symbols []*parsedSymbol
	Edges   []domain.GraphEdge
}

var anchorPattern = regexp.MustCompile(`codexplain:id(?:=|\s|:)([A-Za-z0-9_.-]+)`)

func parseFiles(root string, filenames []string) (*parsedWorkspace, error) {
	result := &parsedWorkspace{Root: root}
	fset := token.NewFileSet()
	for _, filename := range filenames {
		source, err := os.ReadFile(filename)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", filename, err)
		}
		astFile, err := parser.ParseFile(fset, filename, source, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", filename, err)
		}
		file := &parsedFile{
			Path:    relativePath(root, filename),
			Digest:  hashBytes(source),
			Lines:   bytes.Count(source, []byte("\n")) + 1,
			Source:  source,
			AST:     astFile,
			Aliases: make(map[string]string),
		}
		imports, aliases := importInfo(astFile)
		file.Imports = imports
		file.Aliases = aliases

		pkg := astFile.Name.Name
		for _, decl := range astFile.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			symbol := symbolForFunc(fset, file, pkg, fn)
			parsed := &parsedSymbol{Symbol: symbol, Decl: fn, File: file}
			file.Symbols = append(file.Symbols, parsed)
			result.Symbols = append(result.Symbols, parsed)
		}
		result.Files = append(result.Files, file)
	}
	return result, nil
}

func importInfo(file *ast.File) ([]string, map[string]string) {
	var imports []string
	aliases := make(map[string]string)
	for _, spec := range file.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		imports = append(imports, value)
		alias := path.Base(value)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias != "_" && alias != "." {
			aliases[alias] = value
		}
	}
	return imports, aliases
}

func symbolForFunc(fset *token.FileSet, file *parsedFile, pkg string, fn *ast.FuncDecl) domain.Symbol {
	startPos := fset.PositionFor(fn.Pos(), false)
	endPos := fset.PositionFor(fn.End(), false)
	start := startPos.Offset
	end := endPos.Offset
	if start < 0 || end > len(file.Source) || start >= end {
		start, end = 0, len(file.Source)
	}
	code := strings.TrimSpace(string(file.Source[start:end]))
	receiver := receiverName(fn)
	qualified := fn.Name.Name
	if receiver != "" {
		qualified = receiver + "." + qualified
	}
	if pkg != "" {
		qualified = pkg + "." + qualified
	}
	doc := ""
	anchor := ""
	if fn.Doc != nil {
		for _, comment := range fn.Doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
			if doc == "" && !strings.Contains(text, "codexplain:id") {
				doc = text
			}
			if match := anchorPattern.FindStringSubmatch(text); match != nil {
				anchor = match[1]
			}
		}
	}
	var signature strings.Builder
	signature.WriteString("func ")
	_ = printer.Fprint(&signature, fset, fn.Type)
	kind := "function"
	if receiver != "" {
		kind = "method"
	}
	return domain.Symbol{
		Name: fn.Name.Name, QualifiedName: qualified, Kind: kind, Package: pkg,
		Receiver: receiver, Signature: signature.String(), File: file.Path,
		StartLine: startPos.Line, EndLine: endPos.Line, Code: code, Doc: doc,
		CodeDigest: hashBytes([]byte(code)), ShapeDigest: shapeDigest(code, signature.String()),
		Imports: usedImports(file, fn), Anchor: anchor,
	}
}

func receiverName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	switch expr := fn.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if ident, ok := expr.X.(*ast.Ident); ok {
			return ident.Name
		}
	case *ast.IndexExpr:
		if ident, ok := expr.X.(*ast.Ident); ok {
			return ident.Name
		}
	case *ast.Ident:
		return expr.Name
	}
	return ""
}

func usedImports(file *parsedFile, fn *ast.FuncDecl) []string {
	used := make(map[string]bool)
	inspect := func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}
		if importPath, exists := file.Aliases[ident.Name]; exists {
			used[importPath] = true
		}
		return true
	}
	ast.Inspect(fn.Type, inspect)
	ast.Inspect(fn.Body, inspect)
	var imports []string
	for name := range used {
		imports = append(imports, name)
	}
	sort.Strings(imports)
	return imports
}

func shapeDigest(code, signature string) string {
	var out strings.Builder
	var scan scanner.Scanner
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(code))
	scan.Init(file, []byte(code), nil, scanner.ScanComments)
	for {
		pos, tok, lit := scan.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			if pos.IsValid() && lit == "\n" {
				continue
			}
		}
		switch tok {
		case token.IDENT:
			out.WriteString("ID")
		case token.INT, token.FLOAT, token.IMAG, token.CHAR, token.STRING:
			out.WriteString("LIT:")
			out.WriteString(lit)
		default:
			out.WriteString(tok.String())
		}
		out.WriteByte(' ')
	}
	out.WriteString("|SIG:")
	out.WriteString(signature)
	return hashBytes([]byte(out.String()))
}

func assignIdentities(workspace *parsedWorkspace, previous *domain.Snapshot, deps domain.DependencySnapshot) {
	oldByID := make(map[string]domain.Symbol)
	if previous != nil {
		for _, symbol := range previous.Graph.Symbols {
			oldByID[symbol.ID] = symbol
		}
	}
	taken := make(map[string]bool)
	anchorsInUse := make(map[string]bool)
	for _, item := range workspace.Symbols {
		symbol := &item.Symbol
		if symbol.Anchor != "" && !anchorsInUse[symbol.Anchor] {
			if old, ok := matchingAnchor(oldByID, symbol.Anchor); ok {
				symbol.ID = old.ID
				anchorsInUse[symbol.Anchor] = true
			}
		}
	}
	for _, item := range workspace.Symbols {
		if item.Symbol.ID != "" {
			taken[item.Symbol.ID] = true
		}
	}

	matches := matchSymbols(workspace.Symbols, oldByID, taken)
	for current, old := range matches {
		item := workspace.Symbols[current]
		item.Symbol.ID = old.ID
		taken[old.ID] = true
	}
	for _, item := range workspace.Symbols {
		symbol := &item.Symbol
		if symbol.ID != "" {
			continue
		}
		seed := symbol.Package + "|" + symbol.Kind + "|" + symbol.QualifiedName + "|" + symbol.Signature
		symbol.ID = "sym_" + hashBytes([]byte(seed))[:16]
		for taken[symbol.ID] {
			symbol.ID = "sym_" + hashBytes([]byte(seed + "|" + symbol.File))[:16]
			seed += "|collision"
		}
		taken[symbol.ID] = true
	}
	for _, item := range workspace.Symbols {
		item.Symbol.DependencyRefs = nil
		for _, importPath := range item.Symbol.Imports {
			if dep := moduleForImport(importPath, deps, ""); dep != "" {
				item.Symbol.DependencyRefs = append(item.Symbol.DependencyRefs, dep)
			}
		}
	}
}

func matchingAnchor(old map[string]domain.Symbol, anchor string) (domain.Symbol, bool) {
	for _, symbol := range old {
		if symbol.Anchor == anchor {
			return symbol, true
		}
	}
	return domain.Symbol{}, false
}

func compareSymbols(a, b domain.Symbol) int {
	score := 0
	if a.Kind == b.Kind {
		score += 10
	}
	if a.Package == b.Package {
		score += 10
	}
	if a.CodeDigest == b.CodeDigest {
		score += 80
	}
	if a.ShapeDigest == b.ShapeDigest {
		score += 45
	}
	if a.Signature == b.Signature {
		score += 10
	}
	if a.Name == b.Name {
		score += 20
	}
	if a.File == b.File {
		score += 5
	}
	return score
}

func matchSymbols(current []*parsedSymbol, old map[string]domain.Symbol, taken map[string]bool) map[int]domain.Symbol {
	type candidate struct {
		Current int
		OldID   string
		Score   int
	}
	var candidates []candidate
	for index, item := range current {
		if item.Symbol.ID != "" {
			continue
		}
		for id, previous := range old {
			if taken[id] {
				continue
			}
			score := compareSymbols(item.Symbol, previous)
			if score >= 65 {
				candidates = append(candidates, candidate{Current: index, OldID: id, Score: score})
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].OldID != candidates[j].OldID {
			return candidates[i].OldID < candidates[j].OldID
		}
		return candidates[i].Current < candidates[j].Current
	})
	matched := make(map[int]domain.Symbol)
	for _, item := range candidates {
		if _, ok := matched[item.Current]; ok || taken[item.OldID] {
			continue
		}
		matched[item.Current] = old[item.OldID]
		taken[item.OldID] = true
	}
	return matched
}
