package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
	"testing"
)

var (
	bodyParamRe  = regexp.MustCompile(`@Param\s+\S+\s+body\s`)
	acceptJSONRe = regexp.MustCompile(`@Accept\s+json\b`)
)

// TestSwaggerDocumentsJSONBodies fails when a handler reads a JSON request
// body but its swag annotations don't describe it, which leaves the body out
// of the generated OpenAPI spec.
func TestSwaggerDocumentsJSONBodies(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !bindsJSONBody(fn.Body) {
				continue
			}
			checked++
			doc := fn.Doc.Text()
			if !bodyParamRe.MatchString(doc) {
				t.Errorf("%s: %s binds a JSON body but has no `@Param ... body` annotation", fset.Position(fn.Pos()), fn.Name.Name)
			}
			if !acceptJSONRe.MatchString(doc) {
				t.Errorf("%s: %s binds a JSON body but has no `@Accept json` annotation", fset.Position(fn.Pos()), fn.Name.Name)
			}
		}
	}
	if checked == 0 {
		t.Fatal("found no handlers calling ShouldBindJSON; the check is not looking at the right code")
	}
}

func bindsJSONBody(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ShouldBindJSON" {
			found = true
		}
		return !found
	})
	return found
}
