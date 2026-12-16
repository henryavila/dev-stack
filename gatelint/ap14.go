package main

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// newAP14 é o L-AP14 (ADR 0008, AP-14): o caminho do estado (.local/state)
// em literal de texto, em código que não é teste, fora de internal/state
// (o dono único), de cmd/devstack (que monta a raiz padrão, D05-61) e do
// gatelint.
func newAP14(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "ap14",
		Doc:  "L-AP14: caminho do estado fora do dono (ADR 0008, AP-14)",
		Run: func(pass *analysis.Pass) (any, error) {
			if underAny(c.relDir(pass), "internal/state", "cmd/devstack", selfDir) {
				return nil, nil
			}
			stringLits(pass, func(lit *ast.BasicLit, s string) {
				if strings.Contains(s, ".local/state") {
					report(pass, lit.Pos(), "L-AP14", "caminho do estado fora de internal/state; leia-o pela API do state")
				}
			})
			return nil, nil
		},
	}
}
