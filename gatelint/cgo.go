package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// newCgo é o L-CGO (ADR 0023, regra 6; ADR 0024): em internal/** e cmd/**,
// todo arquivo, inclusive teste: (a) cgo, visto pelo import "C" (cgo
// desligado: arquivo ignorado), pelo import de runtime/cgo (cgo ligado: o
// go/packages entrega a sintaxe já processada) e pelas pastas que somem do
// ./... (cgoDirs, no driver); (b) arquivo de fonte que não é Go; (c) a
// diretiva //go:linkname.
func newCgo(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "cgo",
		Doc:  "L-CGO: cgo, fonte que não é Go e go:linkname (ADR 0023, regra 6)",
		Run: func(pass *analysis.Pass) (any, error) {
			if !underAny(c.relDir(pass), "internal", "cmd") {
				return nil, nil
			}
			for _, f := range sources(pass) {
				cgoFile(pass, f)
			}
			cgoPackage(pass)
			for _, name := range pass.OtherFiles {
				otherFile(pass, name)
			}
			return nil, ignoredFiles(pass)
		},
	}
}

// cgoPackage é o sinal do cgo ligado: o pacote importa runtime/cgo. O
// achado vai para o primeiro arquivo escrito à mão; num pacote só de cgo,
// para o primeiro que o //line do cgo leva ao fonte.
func cgoPackage(pass *analysis.Pass) {
	if len(pass.Files) == 0 {
		return
	}
	for _, imp := range pass.Pkg.Imports() {
		if imp.Path() != "runtime/cgo" {
			continue
		}
		report(pass, cgoAnchor(pass), "L-CGO", "pacote com cgo (importa runtime/cgo)")
	}
}

// cgoAnchor é o primeiro arquivo cuja posição, com o //line do cgo, cai
// num .go.
func cgoAnchor(pass *analysis.Pass) token.Pos {
	for _, f := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(f.Package).Filename, ".go") {
			return f.Package
		}
	}
	return pass.Files[0].Package
}

// cgoFile acusa o import "C" e o //go:linkname de um arquivo Go.
func cgoFile(pass *analysis.Pass, f *ast.File) {
	for _, imp := range f.Imports {
		if imp.Path.Value == `"C"` {
			report(pass, imp.Pos(), "L-CGO", `import "C": o produto não usa cgo`)
		}
	}
	for _, g := range f.Comments {
		for _, cm := range g.List {
			if strings.HasPrefix(cm.Text, "//go:linkname") {
				report(pass, cm.Pos(), "L-CGO", "diretiva //go:linkname")
			}
		}
	}
}

// otherFile acusa um arquivo de fonte que não é Go (.s, .c, .syso, ...).
func otherFile(pass *analysis.Pass, name string) {
	// O achado vai para a linha 1; o arquivo não é lido (pode ser binário
	// ou vazio).
	tf := pass.Fset.AddFile(name, -1, 1)
	tf.SetLines([]int{0})
	report(pass, tf.Pos(0), "L-CGO", "arquivo de fonte que não é Go no pacote")
}

// ignoredFiles olha os arquivos que o build da vez deixa de fora (outro
// GOOS, cgo desligado): o .go é lido e conferido como os outros.
func ignoredFiles(pass *analysis.Pass) error {
	for _, name := range pass.IgnoredFiles {
		if !strings.HasSuffix(name, ".go") {
			otherFile(pass, name)
			continue
		}
		src, err := pass.ReadFile(name)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(pass.Fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		cgoFile(pass, f)
	}
	return nil
}

// importsC: o .go importa "C"; posição do import, ou token.NoPos.
func importsC(fset *token.FileSet, name string) (token.Position, bool, error) {
	f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
	if err != nil {
		return token.Position{}, false, err
	}
	for _, imp := range f.Imports {
		if imp.Path.Value == `"C"` {
			return fset.Position(imp.Pos()), true, nil
		}
	}
	return token.Position{}, false, nil
}
