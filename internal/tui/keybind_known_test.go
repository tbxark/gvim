package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// handledActionNames parses the package and returns the action names the root's action
// dispatch handles: the string cases of every switch on the action name, in uiAction and in
// each method it hands the name to, followed through the calls.
func handledActionNames(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	methods := map[string]*ast.FuncDecl{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil {
				methods[fd.Name.Name] = fd
			}
		}
	}
	// param returns the name of the parameter at index i of fd.
	param := func(fd *ast.FuncDecl, i int) string {
		for _, field := range fd.Type.Params.List {
			for _, n := range field.Names {
				if i == 0 {
					return n.Name
				}
				i--
			}
		}
		return ""
	}
	seen := map[string]bool{}
	names := map[string]bool{}
	var visit func(fn, v string)
	visit = func(fn, v string) {
		fd := methods[fn]
		if fd == nil || fd.Body == nil || seen[fn+"/"+v] {
			return
		}
		seen[fn+"/"+v] = true
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SwitchStmt:
				if id, ok := n.Tag.(*ast.Ident); ok && id.Name == v {
					for _, s := range n.Body.List {
						for _, e := range s.(*ast.CaseClause).List {
							if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
								if s, err := strconv.Unquote(lit.Value); err == nil {
									names[s] = true
								}
							}
						}
					}
				}
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				for i, a := range n.Args {
					if id, ok := a.(*ast.Ident); ok && id.Name == v {
						if callee := methods[sel.Sel.Name]; callee != nil {
							visit(sel.Sel.Name, param(callee, i))
						}
					}
				}
			}
			return true
		})
	}
	visit("uiAction", "action")
	return slices.Sorted(func(yield func(string) bool) {
		for n := range names {
			if !yield(n) {
				return
			}
		}
	})
}

// TestKnownActionsCoverTheRootDispatch is the regression test for the hand-kept list of
// root actions drifting from the dispatch: a name the root handles but KnownActions lacks
// is dropped from the user's keybindings.
func TestKnownActionsCoverTheRootDispatch(t *testing.T) {
	handled := handledActionNames(t)
	if len(handled) < 50 {
		t.Fatalf("found only %d handled action names; the parse missed the dispatch", len(handled))
	}
	known := KnownActions()
	var missing []string
	for _, a := range handled {
		if _, ok := slices.BinarySearch(known, a); !ok {
			missing = append(missing, a)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("actions the root handles but KnownActions lacks: %q", missing)
	}
}
