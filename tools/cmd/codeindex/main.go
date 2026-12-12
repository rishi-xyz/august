// Command codeindex writes the Go part of the code index (rule R1,
// .docs/rules/workflow/code-index.md) as Markdown to stdout: every function and
// method in the given packages with its signature, doc summary, location and
// callers. Generated files and tests are skipped.
//
// Usage (from the repo root, inside the Go workspace):
//
//	codeindex ./backend/... ./runner/...
package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/tools/go/packages"
)

// maxCallers caps the callers listed per function to keep rows readable.
const maxCallers = 4

// entry is one indexed function or method.
type entry struct {
	pkg       string // import path
	name      string // Func or Type.Method
	signature string
	summary   string
	file      string // relative to the repo root
	line      int
	callers   []string
	exported  bool
	isMain    bool
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "codeindex:", err)
		os.Exit(1)
	}
}

// run loads the packages matching patterns and writes the Markdown index to w.
func run(patterns []string, w io.Writer) error {
	if len(patterns) == 0 {
		return fmt.Errorf("usage: codeindex <package patterns>")
	}
	root, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getwd: %w", err)
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedModule,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return fmt.Errorf("load packages: %w", err)
	}
	if n := packages.PrintErrors(pkgs); n > 0 {
		return fmt.Errorf("%d package error(s)", n)
	}
	entries := collect(pkgs, root)
	return render(w, entries)
}

// collect indexes every non-generated function declaration and resolves callers.
func collect(pkgs []*packages.Package, root string) []*entry {
	byObj := map[types.Object]*entry{}
	var entries []*entry
	for _, p := range pkgs {
		for _, f := range p.Syntax {
			if ast.IsGenerated(f) {
				continue
			}
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok {
					continue
				}
				obj := p.TypesInfo.Defs[fd.Name]
				if obj == nil {
					continue
				}
				e := newEntry(p, fd, obj, root)
				byObj[obj] = e
				entries = append(entries, e)
			}
		}
	}
	for _, p := range pkgs {
		addCallers(p, byObj)
	}
	return entries
}

// newEntry builds the index entry for one function declaration.
func newEntry(p *packages.Package, fd *ast.FuncDecl, obj types.Object, root string) *entry {
	pos := p.Fset.Position(fd.Pos())
	rel, err := filepath.Rel(root, pos.Filename)
	if err != nil {
		rel = pos.Filename
	}
	qual := types.RelativeTo(p.Types)
	sig := strings.TrimPrefix(types.TypeString(obj.Type(), qual), "func")
	return &entry{
		pkg:       p.PkgPath,
		name:      funcName(fd),
		signature: sig,
		summary:   summary(fd.Doc.Text()),
		file:      filepath.ToSlash(rel),
		line:      pos.Line,
		exported:  obj.Exported(),
		isMain:    p.Name == "main" && fd.Recv == nil && (fd.Name.Name == "main" || fd.Name.Name == "run"),
	}
}

// addCallers records, for each use of an indexed function in p, the enclosing function's name.
func addCallers(p *packages.Package, byObj map[types.Object]*entry) {
	for _, f := range p.Syntax {
		if ast.IsGenerated(f) {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			caller := shortPkg(p.PkgPath) + "." + funcName(fd)
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				if e := byObj[p.TypesInfo.Uses[id]]; e != nil && !slices.Contains(e.callers, caller) {
					e.callers = append(e.callers, caller)
				}
				return true
			})
		}
	}
}

// render writes entries grouped by package as Markdown tables.
func render(w io.Writer, entries []*entry) error {
	slices.SortFunc(entries, func(a, b *entry) int {
		return cmp.Or(cmp.Compare(a.pkg, b.pkg), cmp.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
	})
	var b strings.Builder
	current := ""
	for _, e := range entries {
		if e.pkg != current {
			current = e.pkg
			fmt.Fprintf(&b, "\n### `%s`\n| Name | Signature | Description | Defined in | Used by |\n|---|---|---|---|---|\n", e.pkg)
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | `%s:%d` | %s |\n",
			e.name, cell(e.signature), cell(e.summary), e.file, e.line, cell(usedBy(e)))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// usedBy formats the callers column, labelling entrypoints and uncalled exports.
func usedBy(e *entry) string {
	slices.Sort(e.callers)
	switch {
	case len(e.callers) > maxCallers:
		return fmt.Sprintf("%s, +%d more", strings.Join(e.callers[:maxCallers], ", "), len(e.callers)-maxCallers)
	case len(e.callers) > 0:
		return strings.Join(e.callers, ", ")
	case e.isMain:
		return "entrypoint"
	case e.exported:
		return "exported API / interface"
	default:
		return "unused"
	}
}

// funcName returns "Func" or "Type.Method" for a declaration.
func funcName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if idx, ok := t.(*ast.IndexExpr); ok {
		t = idx.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}

// summary returns the first sentence of a doc comment, on one line. A sentence
// ends at ". " followed by a capital letter, so "e.g. x" stays intact.
func summary(doc string) string {
	doc = strings.Join(strings.Fields(doc), " ")
	if doc == "" {
		return "_(no doc comment)_"
	}
	for i := 0; i+2 < len(doc); i++ {
		if doc[i] == '.' && doc[i+1] == ' ' && unicode.IsUpper(rune(doc[i+2])) {
			return doc[:i+1]
		}
	}
	return doc
}

// shortPkg returns the last element of an import path.
func shortPkg(path string) string {
	return path[strings.LastIndex(path, "/")+1:]
}

// cell escapes text for a Markdown table cell.
func cell(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}
