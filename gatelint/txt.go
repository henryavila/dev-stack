package main

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// newTxt é o L-TXT (ADR 0012, AP-11): num teste, ler um arquivo cujo
// caminho literal, ou o último literal de um filepath.Join, termina em .go
// ou .sh: teste de grep estático no fonte.
func newTxt(_ config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "txt",
		Doc:  "L-TXT: teste que lê fonte (AP-11)",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range sources(pass) {
				if !isTestPos(pass, f.Package) {
					continue
				}
				ast.Inspect(f, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && readsSource(pass, call) {
						report(pass, call.Pos(), "L-TXT", "teste que lê arquivo-fonte; teste o comportamento (AP-11)")
					}
					return true
				})
			}
			return nil, nil
		},
	}
}

func readsSource(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn, ok := callee(pass, call).(*types.Func)
	if !ok {
		return false
	}
	arg := -1
	switch funcKey(fn) {
	case "os.ReadFile", "os.Open", "os.OpenFile":
		arg = 0
	case "io/fs.ReadFile":
		arg = 1
	}
	if arg < 0 || len(call.Args) <= arg {
		return false
	}
	return sourcePath(pass, call.Args[arg])
}

// sourcePath: o caminho constante, ou o último literal de um Join, termina
// em .go ou .sh.
func sourcePath(pass *analysis.Pass, e ast.Expr) bool {
	if s, ok := constString(pass, e); ok {
		return isSourceName(s)
	}
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := callee(pass, call).(*types.Func)
	if !ok || funcKey(fn) != "path/filepath.Join" && funcKey(fn) != "path.Join" {
		return false
	}
	for i := len(call.Args) - 1; i >= 0; i-- {
		if s, ok := constString(pass, call.Args[i]); ok {
			return isSourceName(s)
		}
	}
	return false
}

func isSourceName(s string) bool {
	return strings.HasSuffix(s, ".go") || strings.HasSuffix(s, ".sh")
}
