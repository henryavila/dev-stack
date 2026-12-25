package main

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// newAP5 é o L-AP5 (ADRs 0002 e 0003, AP-5, D05-100): fora de
// internal/domain, nenhuma expressão constante cujo tipo, depois da
// conversão implícita, é um tipo de vocabulário (tipo nomeado de domain com
// base string ou inteira), salvo a referência direta a uma constante
// declarada em domain. Vale em todo .go, inclusive teste.
func newAP5(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "ap5",
		Doc:  "L-AP5: vocabulário em literal fora de domain (AP-5, D05-100)",
		Run: func(pass *analysis.Pass) (any, error) {
			if strings.TrimSuffix(pass.Pkg.Path(), "_test") == c.vocabPkg {
				return nil, nil
			}
			for _, f := range sources(pass) {
				ast.Inspect(f, func(n ast.Node) bool {
					e, ok := n.(ast.Expr)
					if !ok {
						return true
					}
					return !vocabLiteral(pass, c, e)
				})
			}
			return nil, nil
		},
	}
}

// vocabLiteral informa e devolve verdadeiro quando e é uma expressão
// constante de vocabulário que não é a referência direta a uma constante de
// domain; também devolve verdadeiro na referência direta, para a inspeção
// não descer nela.
func vocabLiteral(pass *analysis.Pass, c config, e ast.Expr) bool {
	if _, ok := e.(*ast.ParenExpr); ok {
		return false
	}
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || !isVocab(c, tv.Type) {
		return false
	}
	if domainConst(pass, c, e) {
		return true
	}
	report(pass, e.Pos(), "L-AP5", "valor de %s escrito como literal; use a constante declarada em domain", types.TypeString(tv.Type, nil))
	return true
}

func isVocab(c config, t types.Type) bool {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != c.vocabPkg {
		return false
	}
	b, ok := n.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsString|types.IsInteger) != 0
}

func domainConst(pass *analysis.Pass, c config, e ast.Expr) bool {
	var id *ast.Ident
	switch x := e.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return false
	}
	k, ok := pass.TypesInfo.Uses[id].(*types.Const)
	return ok && k.Pkg() != nil && k.Pkg().Path() == c.vocabPkg
}
