package main

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// newSec é o L-SEC (ADR 0004, D05-97, D05-98): (a) valor que contém Secret
// passado a fmt, log, slog, errors, aos métodos de log e de nome de teste e
// aos embutidos print, println e panic; (b) o resultado de Reveal, direto
// ou convertido, passado a esses destinos ou a Write, WriteString e
// io.WriteString; (c) uso de Reveal fora da lista e do pacote do tipo.
func newSec(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "sec",
		Doc:  "L-SEC: Secret e Reveal fora do lugar (ADR 0004)",
		Run: func(pass *analysis.Pass) (any, error) {
			home := samePkg(pass, c.secretPkg)
			listed := slices.Contains(c.revealDirs, c.relDir(pass)) && c.relDir(pass) != ""
			if !home && !listed {
				revealUses(pass, c)
			}
			for _, f := range sources(pass) {
				if home && isTestPos(pass, f.Package) {
					continue // os testes do tipo provam a máscara e a cópia
				}
				ast.Inspect(f, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok {
						secretSink(pass, c, call, listed)
					}
					return true
				})
			}
			return nil, nil
		},
	}
}

// samePkg: o pacote analisado é path ou o pacote de teste externo dele.
func samePkg(pass *analysis.Pass, path string) bool {
	p := pass.Pkg.Path()
	return p == path || p == path+"_test"
}

// revealUses é o (c): a chamada, o valor de método, a expressão de método e
// a chamada por interface de um método Reveal.
func revealUses(pass *analysis.Pass, c config) {
	funcUses(pass, func(id *ast.Ident, fn *types.Func) {
		if isReveal(c, fn) {
			report(pass, id.Pos(), "L-SEC", "%s fora da lista de pacotes que leem segredo (D05-98)", c.reveal)
		}
	})
}

// isReveal: fn é o Reveal do Secret ou um método Reveal de interface.
func isReveal(c config, fn *types.Func) bool {
	if fn.Name() != c.reveal || !isMethod(fn) {
		return false
	}
	sig, _ := fn.Type().(*types.Signature)
	if types.IsInterface(sig.Recv().Type()) {
		return true
	}
	return isSecret(c, recvNamed(fn))
}

func isSecret(c config, t types.Type) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == c.secretPkg &&
		n.Obj().Name() == c.secretType
}

// hasSecret: o tipo contém um Secret, em qualquer profundidade de ponteiro,
// slice, array, mapa, canal ou campo de struct (exportado ou não). Não olha
// atrás de interface.
func hasSecret(c config, t types.Type, seen map[types.Type]bool) bool {
	t = types.Unalias(t)
	if seen[t] {
		return false
	}
	seen[t] = true
	if isSecret(c, t) {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return hasSecret(c, u.Elem(), seen)
	case *types.Slice:
		return hasSecret(c, u.Elem(), seen)
	case *types.Array:
		return hasSecret(c, u.Elem(), seen)
	case *types.Chan:
		return hasSecret(c, u.Elem(), seen)
	case *types.Map:
		return hasSecret(c, u.Key(), seen) || hasSecret(c, u.Elem(), seen)
	case *types.Struct:
		for i := range u.NumFields() {
			if hasSecret(c, u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}
