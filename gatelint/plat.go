package main

import (
	"go/ast"
	"go/build/constraint"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// newPlat é o L-PLAT (ADR 0009, D05-34, D05-99): (a) comparação ou case com
// runtime.GOOS ou com nome de plataforma, fora de internal/platform e do
// gatelint; (b) build constraint de GOOS e sufixo de GOOS no nome do
// arquivo, fora de internal/platform e internal/host/real. Todo .go.
func newPlat(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "plat",
		Doc:  "L-PLAT: plataforma fora de internal/platform (ADR 0009)",
		Run: func(pass *analysis.Pass) (any, error) {
			rel := c.relDir(pass)
			for _, f := range sources(pass) {
				if !underAny(rel, "internal/platform", selfDir) {
					platCompares(pass, f)
				}
				if !underAny(rel, "internal/platform", "internal/host/real") {
					platFile(pass, f)
				}
			}
			return nil, nil
		},
	}
}

func platCompares(pass *analysis.Pass, f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if (x.Op == token.EQL || x.Op == token.NEQ || x.Op == token.LSS || x.Op == token.LEQ || x.Op == token.GTR || x.Op == token.GEQ) && (platExpr(pass, x.X) || platExpr(pass, x.Y)) {
				report(pass, x.Pos(), "L-PLAT", "comparação de plataforma fora de internal/platform")
			}
		case *ast.SwitchStmt:
			if x.Tag != nil && isGOOS(pass, x.Tag) {
				report(pass, x.Tag.Pos(), "L-PLAT", "switch em runtime.GOOS fora de internal/platform")
			}
		case *ast.CaseClause:
			for _, e := range x.List {
				if platName(pass, e) {
					report(pass, e.Pos(), "L-PLAT", "case com nome de plataforma fora de internal/platform")
				}
			}
		}
		return true
	})
}

func platExpr(pass *analysis.Pass, e ast.Expr) bool {
	return isGOOS(pass, e) || platName(pass, e)
}

func isGOOS(pass *analysis.Pass, e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	k, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Const)
	return ok && k.Pkg() != nil && k.Pkg().Path() == "runtime" && k.Name() == "GOOS"
}

func platName(pass *analysis.Pass, e ast.Expr) bool {
	s, ok := constString(pass, e)
	return ok && set("linux", "darwin", "windows", "wsl", "macos")[s]
}

// platFile é o (b): a linha //go:build (ou // +build) e o nome do arquivo.
func platFile(pass *analysis.Pass, f *ast.File) {
	for _, g := range f.Comments {
		if g.Pos() > f.Package {
			break
		}
		for _, cm := range g.List {
			if !constraint.IsGoBuild(cm.Text) && !constraint.IsPlusBuild(cm.Text) {
				continue
			}
			if x, err := constraint.Parse(cm.Text); err == nil && hasGOOSTag(x) {
				report(pass, f.Package, "L-PLAT", "build constraint de GOOS (%s) fora de internal/platform e internal/host/real", cm.Text)
			}
		}
	}
	name := pass.Fset.File(f.Package).Name()
	if goosSuffix(filepath.Base(name)) {
		report(pass, f.Package, "L-PLAT", "sufixo de GOOS no nome do arquivo fora de internal/platform e internal/host/real")
	}
}

// hasGOOSTag: a expressão cita uma tag de GOOS, em qualquer forma (linux,
// !windows, unix && x).
func hasGOOSTag(x constraint.Expr) bool {
	switch e := x.(type) {
	case *constraint.TagExpr:
		return knownOS()[e.Tag]
	case *constraint.NotExpr:
		return hasGOOSTag(e.X)
	case *constraint.AndExpr:
		return hasGOOSTag(e.X) || hasGOOSTag(e.Y)
	case *constraint.OrExpr:
		return hasGOOSTag(e.X) || hasGOOSTag(e.Y)
	}
	return false
}

func knownOS() map[string]bool {
	return set("aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios",
		"js", "linux", "nacl", "netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows",
		"zos", "unix")
}

func knownArch() map[string]bool {
	return set("386", "amd64", "amd64p32", "arm", "armbe", "arm64", "arm64be", "loong64",
		"mips", "mipsle", "mips64", "mips64le", "mips64p32", "mips64p32le", "ppc", "ppc64",
		"ppc64le", "riscv", "riscv64", "s390", "s390x", "sparc", "sparc64", "wasm")
}

// goosSuffix: nome_GOOS.go, nome_GOOS_GOARCH.go e as formas _test.go.
func goosSuffix(base string) bool {
	stem := strings.TrimSuffix(strings.TrimSuffix(base, ".go"), "_test")
	parts := strings.Split(stem, "_")
	n := len(parts)
	if n < 2 {
		return false
	}
	if knownOS()[parts[n-1]] && parts[n-1] != "unix" {
		return true
	}
	return n >= 3 && knownArch()[parts[n-1]] && knownOS()[parts[n-2]] && parts[n-2] != "unix"
}
