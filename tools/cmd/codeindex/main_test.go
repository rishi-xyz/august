package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestSummary(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"":                                       "_(no doc comment)_",
		"Load reads config.\nIt validates it.\n": "Load reads config.",
		"Picks one, e.g. the best. More text.":   "Picks one, e.g. the best.",
		"No full stop":                           "No full stop",
	}
	for in, want := range tests {
		if got := summary(in); got != want {
			t.Errorf("summary(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFuncName(t *testing.T) {
	t.Parallel()
	src := "package p\nfunc F() {}\nfunc (s *S) M() {}\nfunc (g G[T]) N() {}\n"
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range f.Decls {
		got = append(got, funcName(d.(*ast.FuncDecl)))
	}
	want := []string{"F", "S.M", "G.N"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("funcName #%d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestUsedBy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		e    entry
		want string
	}{
		{"callers sorted", entry{callers: []string{"b.Y", "a.X"}}, "a.X, b.Y"},
		{"capped", entry{callers: []string{"a", "b", "c", "d", "e", "f"}}, "a, b, c, d, +2 more"},
		{"entrypoint", entry{isMain: true}, "entrypoint"},
		{"exported", entry{exported: true}, "exported API / interface"},
		{"unused", entry{}, "unused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := usedBy(&tt.e); got != tt.want {
				t.Errorf("usedBy() = %q, want %q", got, tt.want)
			}
		})
	}
}
