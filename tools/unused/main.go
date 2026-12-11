// Command unused lists top-level functions, constants, variables and types that nothing refers to. It stands in
// for staticcheck and deadcode until they load Go 1.27. It matches by name, so it misses an unused declaration
// whose name is used elsewhere, and it skips methods, which the framework calls by interface (JobName, Handle,
// Failed, Rules…), and typed constants, which list an enum's values.
//
//	go run ./tools/unused
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type declaration struct {
	name     string
	position token.Position
}

func main() {
	files := token.NewFileSet()
	var declared []declaration
	uses := map[string]int{}

	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (entry.Name() == "node_modules" || entry.Name() == "vendor" || strings.HasPrefix(entry.Name(), ".")) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		testFile := strings.HasSuffix(path, "_test.go")
		if !testFile {
			declared = append(declared, declarationsOf(files, file)...)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if ident, ok := node.(*ast.Ident); ok {
				uses[ident.Name]++
			}
			return true
		})

		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var unused []declaration
	for _, d := range declared {
		if uses[d.name] <= 1 {
			unused = append(unused, d)
		}
	}
	sort.Slice(unused, func(i, j int) bool { return unused[i].position.String() < unused[j].position.String() })
	for _, d := range unused {
		fmt.Printf("%s: %s\n", d.position, d.name)
	}
	if len(unused) > 0 {
		os.Exit(1)
	}
}

func declarationsOf(files *token.FileSet, file *ast.File) []declaration {
	var found []declaration
	add := func(ident *ast.Ident) {
		if ident.Name != "_" && ident.Name != "main" && ident.Name != "init" {
			found = append(found, declaration{ident.Name, files.Position(ident.Pos())})
		}
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil {
				add(decl.Name)
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.ValueSpec:
					// A typed constant is one value of an enum, which lists every value its column allows.
					if decl.Tok == token.CONST && spec.Type != nil {
						continue
					}
					for _, name := range spec.Names {
						add(name)
					}
				case *ast.TypeSpec:
					add(spec.Name)
				}
			}
		}
	}

	return found
}
