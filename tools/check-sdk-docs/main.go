// check-sdk-docs verifies that the public SDK declarations and fields have Go
// documentation, and optionally compares production Go tokens with a baseline.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	baseline := flag.String("baseline", "", "optional JSON map of production Go token hashes")
	flag.Parse()
	paths, err := filepath.Glob("sdk/hip4/*.go")
	if err != nil {
		panic(err)
	}
	fs := token.NewFileSet()
	missing := []string{}
	hashes := map[string]string{}
	check := func(p string, pos token.Pos, doc *ast.CommentGroup) {
		if doc == nil || strings.TrimSpace(doc.Text()) == "" {
			missing = append(missing, fmt.Sprintf("%s:%d missing public documentation", p, fs.Position(pos).Line))
		}
	}
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		source, e := os.ReadFile(p)
		if e != nil {
			panic(e)
		}
		f, e := parser.ParseFile(fs, p, source, parser.ParseComments)
		if e != nil {
			panic(e)
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !ast.IsExported(d.Name.Name) {
					continue
				}
				if d.Recv != nil {
					x := d.Recv.List[0].Type
					if star, ok := x.(*ast.StarExpr); ok {
						x = star.X
					}
					if index, ok := x.(*ast.IndexExpr); ok {
						x = index.X
					}
					id, ok := x.(*ast.Ident)
					if !ok || !ast.IsExported(id.Name) {
						continue
					}
				}
				check(p, d.Pos(), d.Doc)
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if !ast.IsExported(s.Name.Name) {
							continue
						}
						doc := s.Doc
						if doc == nil && len(d.Specs) == 1 {
							doc = d.Doc
						}
						check(p, s.Pos(), doc)
						if st, ok := s.Type.(*ast.StructType); ok {
							for _, field := range st.Fields.List {
								for _, name := range field.Names {
									if ast.IsExported(name.Name) {
										check(p, field.Pos(), field.Doc)
									}
								}
							}
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if ast.IsExported(name.Name) {
								doc := s.Doc
								if doc == nil && len(d.Specs) == 1 {
									doc = d.Doc
								}
								check(p, s.Pos(), doc)
							}
						}
					}
				}
			}
		}
		var scan scanner.Scanner
		scan.Init(token.NewFileSet().AddFile(p, -1, len(source)), source, nil, 0)
		h := sha256.New()
		for {
			_, kind, literal := scan.Scan()
			if kind == token.EOF {
				break
			}
			fmt.Fprintf(h, "%d:%q\n", kind, literal)
		}
		hashes[p] = hex.EncodeToString(h.Sum(nil))
	}
	if *baseline != "" {
		data, e := os.ReadFile(*baseline)
		if e != nil {
			panic(e)
		}
		var expected map[string]string
		if json.Unmarshal(data, &expected) != nil {
			panic("invalid token manifest")
		}
		if len(expected) != len(hashes) {
			missing = append(missing, "SDK production file set differs from baseline")
		}
		for name, hash := range expected {
			if hashes[name] != hash {
				missing = append(missing, name+": runtime tokens differ from SDK baseline")
			}
		}
	}
	if len(missing) > 0 {
		for _, problem := range missing {
			fmt.Fprintln(os.Stderr, problem)
		}
		os.Exit(1)
	}
	fmt.Printf("Public SDK declarations and fields documented across %d production files.\n", len(hashes))
	if *baseline != "" {
		fmt.Println("Production Go tokens match the verified SDK baseline; changes are documentation-only.")
	}
}
