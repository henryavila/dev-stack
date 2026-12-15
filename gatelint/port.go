package main

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

// newPort é o L-PORT (ADR 0023, regra 6): em internal/provider/** e
// internal/platform/**, inclusive nos testes, nenhum uso (chamada, valor ou
// expressão de método) das funções que leem o host por dentro sem o pacote
// delas estar na lista de negação do depguard.
func newPort(c config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "port",
		Doc:  "L-PORT: leitura do host sem porta em provider e platform (ADR 0023, regra 6)",
		Run: func(pass *analysis.Pass) (any, error) {
			if !underAny(c.relDir(pass), "internal/provider", "internal/platform") {
				return nil, nil
			}
			keyUses(pass, hostReaders(), func(id *ast.Ident, key string) {
				report(pass, id.Pos(), "L-PORT", "%s lê o host por dentro; use a porta (host.ReadFS, fs.FS)", key)
			})
			return nil, nil
		},
	}
}

func hostReaders() map[string]bool {
	return set("path/filepath.Walk", "path/filepath.WalkDir", "path/filepath.Glob",
		"path/filepath.EvalSymlinks", "path/filepath.Abs",
		"text/template.ParseFiles", "text/template.ParseGlob",
		"text/template.Template.ParseFiles", "text/template.Template.ParseGlob",
		"html/template.ParseFiles", "html/template.ParseGlob",
		"html/template.Template.ParseFiles", "html/template.Template.ParseGlob",
		"archive/zip.OpenReader", "debug/elf.Open", "debug/macho.Open", "debug/macho.OpenFat",
		"debug/pe.Open", "debug/plan9obj.Open", "debug/buildinfo.ReadFile")
}
