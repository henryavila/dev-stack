package main

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// newAP2a é o L-AP2a (ADR 0002, AP-2, D05-99): (a) variável de pacote fora
// das duas formas do D05-99, em código que não é teste; (b) atribuição a
// variável de pacote, de qualquer pacote, e (c) as funções que mudam o
// estado global do log da biblioteca padrão, em todo .go.
func newAP2a(_ config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "ap2a",
		Doc:  "L-AP2a: estado de pacote mutável (ADR 0002, AP-2)",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range sources(pass) {
				if !isTestPos(pass, f.Package) {
					packageVars(pass, f)
				}
				packageWrites(pass, f)
			}
			keyUses(pass, globalLogFuncs(), func(id *ast.Ident, key string) {
				report(pass, id.Pos(), "L-AP2a", "%s muda o estado global do log; monte um logger próprio e passe-o por construtor", key)
			})
			return nil, nil
		},
	}
}

func globalLogFuncs() map[string]bool {
	return set("log/slog.SetDefault", "log/slog.SetLogLoggerLevel", "log.SetOutput", "log.SetFlags", "log.SetPrefix")
}

func packageVars(pass *analysis.Pass, f *ast.File) {
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, s := range gd.Specs {
			vs, ok := s.(*ast.ValueSpec)
			if ok && !errVar(pass, vs) && !assertVar(pass, vs) {
				report(pass, vs.Pos(), "L-AP2a", "variável de pacote %s; só valem var ErrX = errors.New(\"...\") e var _ I = (*T)(nil) (D05-99)", vs.Names[0].Name)
			}
		}
	}
}

// errVar: var ErrX = errors.New("...").
func errVar(pass *analysis.Pass, vs *ast.ValueSpec) bool {
	if len(vs.Names) != 1 || len(vs.Values) != 1 || vs.Type != nil {
		return false
	}
	name := vs.Names[0].Name
	if len(name) < 3 || name[:3] != "Err" {
		return false
	}
	call, ok := vs.Values[0].(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	fn, ok := callee(pass, call).(*types.Func)
	if !ok || funcKey(fn) != "errors.New" {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	return ok && lit.Kind == token.STRING
}

// assertVar: var _ I = (*T)(nil).
func assertVar(pass *analysis.Pass, vs *ast.ValueSpec) bool {
	if len(vs.Names) != 1 || vs.Names[0].Name != "_" || vs.Type == nil || len(vs.Values) != 1 {
		return false
	}
	call, ok := vs.Values[0].(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	if _, ok := ast.Unparen(call.Fun).(*ast.StarExpr); !ok {
		return false
	}
	id, ok := call.Args[0].(*ast.Ident)
	if !ok {
		return false
	}
	_, isNil := pass.TypesInfo.Uses[id].(*types.Nil)
	return isNil
}

// packageWrites acusa a atribuição (=, op=, ++, -- e range com =) a variável de pacote.
func packageWrites(pass *analysis.Pass, f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE {
				return true
			}
			for _, l := range s.Lhs {
				packageWrite(pass, l)
			}
		case *ast.IncDecStmt:
			packageWrite(pass, s.X)
		case *ast.RangeStmt:
			if s.Tok != token.DEFINE {
				packageWrite(pass, s.Key)
				packageWrite(pass, s.Value)
			}
		}
		return true
	})
}

func packageWrite(pass *analysis.Pass, e ast.Expr) {
	if e == nil {
		return
	}
	var id *ast.Ident
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return
	}
	v, ok := pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || v.Pkg().Scope().Lookup(v.Name()) != v {
		return
	}
	report(pass, id.Pos(), "L-AP2a", "atribuição à variável de pacote %s.%s", v.Pkg().Name(), v.Name())
}
