package main

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// newAP13 é o L-AP13 (ADR 0002, AP-13): os.Stdout.Fd() e os.Stdout.Stat()
// testam o TTY no stdout em vez do /dev/tty. Código que não é teste, sem
// exceção.
func newAP13(_ config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "ap13",
		Doc:  "L-AP13: TTY testado no stdout (AP-13)",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range sources(pass) {
				if isTestPos(pass, f.Package) {
					continue
				}
				ast.Inspect(f, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && stdoutProbe(pass, call) {
						report(pass, call.Pos(), "L-AP13", "TTY testado no stdout; teste o /dev/tty")
					}
					return true
				})
			}
			return nil, nil
		},
	}
}

func stdoutProbe(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Fd" && sel.Sel.Name != "Stat" {
		return false
	}
	x, ok := ast.Unparen(sel.X).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v, ok := pass.TypesInfo.Uses[x.Sel].(*types.Var)
	return ok && v.Pkg() != nil && v.Pkg().Path() == "os" && v.Name() == "Stdout"
}
