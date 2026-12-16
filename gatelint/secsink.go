package main

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// sink é um destino do L-SEC: os argumentos que ele recebe e se é uma
// escrita (Write, WriteString, io.WriteString), que a lista do Reveal libera
// para o resultado de Reveal (ADR 0004, item 4).
type sink struct {
	name   string
	args   []ast.Expr
	writer bool
}

// secretSink é o (a) e o (b) do L-SEC numa chamada.
func secretSink(pass *analysis.Pass, c config, call *ast.CallExpr, listed bool) {
	s, ok := sinkOf(pass, call)
	if !ok {
		return
	}
	for _, a := range s.args {
		tv, ok := pass.TypesInfo.Types[a]
		if !s.writer && ok && tv.Type != nil && hasSecret(c, tv.Type, map[types.Type]bool{}) {
			report(pass, a.Pos(), "L-SEC", "valor com %s passado a %s", c.secretType, s.name)
			continue
		}
		if revealResult(pass, c, a) && (!s.writer || !listed) {
			report(pass, a.Pos(), "L-SEC", "resultado de %s passado a %s", c.reveal, s.name)
		}
	}
}

func sinkOf(pass *analysis.Pass, call *ast.CallExpr) (sink, bool) {
	switch fn := callee(pass, call).(type) {
	case *types.Builtin:
		switch fn.Name() {
		case "print", "println", "panic":
			return sink{name: fn.Name(), args: call.Args}, true
		}
	case *types.Func:
		return funcSink(fn, call)
	}
	return sink{}, false
}

func funcSink(fn *types.Func, call *ast.CallExpr) (sink, bool) {
	name := funcKey(fn)
	if fn.Pkg() != nil && set("fmt", "log", "log/slog", "errors")[fn.Pkg().Path()] {
		return sink{name: name, args: call.Args}, true
	}
	if r := recvNamed(fn); r != nil && r.Obj().Pkg() != nil && r.Obj().Pkg().Path() == "testing" {
		if fn.Name() == "Run" && len(call.Args) > 0 {
			return sink{name: name, args: call.Args[:1]}, true
		}
		if set("Log", "Logf", "Error", "Errorf", "Fatal", "Fatalf", "Skip", "Skipf", "Attr")[fn.Name()] {
			return sink{name: name, args: call.Args}, true
		}
	}
	if name == "io.WriteString" || isMethod(fn) && (fn.Name() == "Write" || fn.Name() == "WriteString") {
		return sink{name: fn.Name(), args: call.Args, writer: true}, true
	}
	return sink{}, false
}

// revealResult: e é uma chamada de Reveal, direta ou dentro de conversões.
func revealResult(pass *analysis.Pass, c config, e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	if tv, ok := pass.TypesInfo.Types[call.Fun]; ok && tv.IsType() {
		return len(call.Args) == 1 && revealResult(pass, c, call.Args[0])
	}
	fn, ok := callee(pass, call).(*types.Func)
	return ok && isReveal(c, fn)
}
