package main

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// newAbs é o L-ABS (ADR 0009, D05-34): literal de texto com caminho
// absoluto do sistema (/etc, /usr, /var, /run, /lib, /opt), em código que
// não é teste, fora de internal/platform e do gatelint.
func newAbs(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "abs",
		Doc:  "L-ABS: caminho absoluto do sistema fora de internal/platform (ADR 0009)",
		Run: func(pass *analysis.Pass) (any, error) {
			if underAny(c.relDir(pass), "internal/platform", selfDir) {
				return nil, nil
			}
			stringLits(pass, func(lit *ast.BasicLit, s string) {
				for _, p := range []string{"/etc", "/usr", "/var", "/run", "/lib", "/opt"} {
					if s == p || strings.HasPrefix(s, p+"/") {
						report(pass, lit.Pos(), "L-ABS", "caminho absoluto %s fora de internal/platform", p)
						return
					}
				}
			})
			return nil, nil
		},
	}
}

// stringLits chama f para cada literal de texto dos arquivos que não são
// teste.
func stringLits(pass *analysis.Pass, f func(lit *ast.BasicLit, s string)) {
	for _, file := range sources(pass) {
		if isTestPos(pass, file.Package) {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok {
				return true
			}
			if s, ok := constString(pass, lit); ok {
				f(lit, s)
			}
			return true
		})
	}
}
