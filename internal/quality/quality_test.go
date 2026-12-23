// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package quality

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../.."

type source struct {
	path string
	file *ast.File
	fset *token.FileSet
	raw  []byte
}

func sources(t *testing.T) []source {
	t.Helper()
	var out []source
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "node_modules" || n == "data" || (strings.HasPrefix(n, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, raw, parser.ParseComments)
		if err != nil {
			return err
		}
		out = append(out, source{path, f, fset, raw})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 20 {
		t.Fatalf("only %d Go files found – wrong root?", len(out))
	}
	return out
}

// Every Go file starts with the REUSE header, so that the license is clear even without the tool being installed.
func TestEverySourceHasALicenseHeader(t *testing.T) {
	for _, s := range sources(t) {
		head := string(s.raw)
		if len(head) > 400 {
			head = head[:400]
		}
		if !strings.HasPrefix(head, "// SPDX-FileCopyrightText: ") || !strings.Contains(head, "\n//\n// SPDX-License-Identifier: MIT\n") {
			t.Errorf("%s: SPDX header missing or not in the standard form", s.path)
		}
	}
}

func isTest(s source) bool { return strings.HasSuffix(s.path, "_test.go") }

func TestSourcesAreGofmtClean(t *testing.T) {
	for _, s := range sources(t) {
		formatted, err := format.Source(s.raw)
		if err != nil {
			t.Errorf("%s: %v", s.path, err)
		} else if !bytes.Equal(formatted, s.raw) {
			t.Errorf("%s is not gofmt-clean", s.path)
		}
	}
}

func TestEveryPackageHasADocComment(t *testing.T) {
	documented := map[string]bool{}
	for _, s := range sources(t) {
		dir := filepath.Dir(s.path)
		if _, seen := documented[dir]; !seen {
			documented[dir] = false
		}
		if s.file.Doc != nil && !isTest(s) || s.file.Doc != nil && strings.HasSuffix(s.path, "doc.go") {
			want := "Package " + s.file.Name.Name
			if s.file.Name.Name == "main" {
				want = "Command "
			}
			if !strings.HasPrefix(s.file.Doc.Text(), want) {
				t.Errorf("%s: package comment must start with %q", s.path, want)
			}
			documented[dir] = true
		}
	}
	for dir, ok := range documented {
		if !ok {
			t.Errorf("%s: package comment missing", dir)
		}
	}
}

func TestExportedNamesAreDocumented(t *testing.T) {
	for _, s := range sources(t) {
		if isTest(s) {
			continue
		}
		pos := func(p token.Pos) string { return s.fset.Position(p).String() }
		check := func(p token.Pos, name string, doc *ast.CommentGroup) {
			switch {
			case doc == nil:
				t.Errorf("%s: %s has no doc comment", pos(p), name)
			case !strings.HasPrefix(doc.Text(), name+" "):
				t.Errorf("%s: doc comment of %s must start with its name", pos(p), name)
			}
		}
		for _, decl := range s.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() || !receiverExported(d) {
					continue
				}
				check(d.Pos(), d.Name.Name, d.Doc)
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch sp := spec.(type) {
					case *ast.TypeSpec:
						if sp.Name.IsExported() {
							doc := sp.Doc
							if doc == nil && len(d.Specs) == 1 {
								doc = d.Doc
							}
							check(sp.Pos(), sp.Name.Name, doc)
						}
					case *ast.ValueSpec:
						for _, n := range sp.Names {
							if n.IsExported() && d.Doc == nil && sp.Doc == nil {
								t.Errorf("%s: %s has no doc comment", pos(sp.Pos()), n.Name)
							}
						}
					}
				}
			}
		}
	}
}

func receiverExported(d *ast.FuncDecl) bool {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return true
	}
	typ := d.Recv.List[0].Type
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = star.X
	}
	id, ok := typ.(*ast.Ident)
	return ok && id.IsExported()
}

func TestNoInitFunctionsAndNoPrintingFromLibraries(t *testing.T) {
	for _, s := range sources(t) {
		if isTest(s) {
			continue
		}
		inCmd := strings.Contains(filepath.ToSlash(s.path), "/cmd/")
		ast.Inspect(s.file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Recv == nil && x.Name.Name == "init" {
					t.Errorf("%s: init function (use explicit setup)", s.fset.Position(x.Pos()))
				}
			case *ast.CallExpr:
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok && !inCmd {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" && strings.HasPrefix(sel.Sel.Name, "Print") {
						t.Errorf("%s: libraries must not print (return errors or use log/slog)", s.fset.Position(x.Pos()))
					}
				}
				if id, ok := x.Fun.(*ast.Ident); ok && (id.Name == "print" || id.Name == "println") {
					t.Errorf("%s: builtin %s", s.fset.Position(x.Pos()), id.Name)
				}
			}
			return true
		})
	}
}
