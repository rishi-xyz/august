// Command schemagen writes the JSON Schema of `august.yml` (config.Schema),
// described with the doc comments of the config package. `make gen` runs it:
//
//	schemagen <config package dir> <output file>
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/august-dev/august/runner/config"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: schemagen <config package dir> <output file>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "schemagen:", err)
		os.Exit(1)
	}
}

func run(dir, out string) error {
	docs, err := readDocs(dir)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(config.Schema(docs), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(b, '\n'), 0o644) //nolint:gosec // a public schema file in the repository
}

// readDocs collects the doc comments of the package's types and their
// fields, keyed as config.Docs expects.
func readDocs(dir string) (config.Docs, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	pkg, err := doc.NewFromFiles(fset, files, "github.com/august-dev/august/runner/config")
	if err != nil {
		return nil, err
	}
	docs := config.Docs{}
	for _, t := range pkg.Types {
		docs[t.Name] = typeDoc(t.Name, t.Doc)
		for _, spec := range t.Decl.Specs {
			st, ok := spec.(*ast.TypeSpec).Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, f := range st.Fields.List {
				for _, n := range f.Names {
					docs[t.Name+"."+n.Name] = oneLine(f.Doc.Text())
				}
			}
		}
	}
	return docs, nil
}

// typeDoc drops the Go convention "Name is" from a type's comment:
// "App is how to build…" describes the field as "How to build…".
func typeDoc(name, text string) string {
	s := oneLine(text)
	if rest, ok := strings.CutPrefix(s, name+" is "); ok && rest != "" {
		return strings.ToUpper(rest[:1]) + rest[1:]
	}
	return s
}

// oneLine joins a comment's lines.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
