package main

import (
	"errors"
	"fmt"
	"go/types"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

// Códigos do gatelint (ADR 0024, item 10).
const (
	exitOK         = 0 // nenhum diagnóstico
	exitFound      = 1 // algum diagnóstico, tudo carregado
	exitIncomplete = 2 // carga, tipo, lint que falhou ou tipo do item 11 ausente
)

// job é uma rodada do analisador.
type job struct {
	dir       string // pasta de onde os padrões são lidos; "" é a atual
	patterns  []string
	cfg       config
	analyzers []*analysis.Analyzer
	out       io.Writer // diagnósticos
	errOut    io.Writer // erros
}

func loadMode() packages.LoadMode {
	return packages.LoadSyntax | packages.NeedModule
}

// lint carrega os pacotes com os testes, tira os main gerados pelo go test,
// confere os tipos do item 11 e roda os lints pelo checker. Erro de carga
// vence diagnóstico; no pacote com erro, só o erro sai. Saída que não se
// consegue escrever também é 2.
func lint(j job) int {
	lines, errs := check(j)
	code := exitOK
	switch {
	case len(errs) > 0:
		code = exitIncomplete
	case len(lines) > 0:
		code = exitFound
	}
	if err := emit(j.errOut, errs, "gatelint: erro: "); err != nil {
		return exitIncomplete
	}
	if err := emit(j.out, lines, ""); err != nil {
		return exitIncomplete
	}
	return code
}

// check devolve os diagnósticos, já ordenados e sem repetição, e os erros.
func check(j job) (lines, errs []string) {
	pkgs, err := packages.Load(&packages.Config{Mode: loadMode(), Dir: j.dir, Tests: true}, j.patterns...)
	if err != nil {
		return nil, []string{"carga: " + err.Error()}
	}
	roots := withoutTestMains(pkgs)
	good, errs := loadErrors(roots)
	if err := checkTypes(roots, j.cfg); err != nil {
		return nil, append(errs, err.Error()+"; nada foi verificado")
	}
	lines, err = analyze(j, good)
	if err != nil {
		errs = append(errs, err.Error())
	}
	if slices.ContainsFunc(j.analyzers, func(a *analysis.Analyzer) bool { return a.Name == "cgo" }) {
		more, err := cgoDirs(j.cfg, roots, good)
		if err != nil {
			errs = append(errs, err.Error())
		}
		lines = append(lines, more...)
	}
	slices.Sort(lines)
	return slices.Compact(lines), errs
}

// emit escreve uma linha por item, com o prefixo dado.
func emit(w io.Writer, items []string, prefix string) error {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(prefix + it + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// withoutTestMains tira os pacotes main que o go test gera (<pkg>.test),
// pelo caminho do pacote, e deixa p, p [p.test] e p_test [p.test].
func withoutTestMains(pkgs []*packages.Package) []*packages.Package {
	var out []*packages.Package
	for _, p := range pkgs {
		if !strings.HasSuffix(p.PkgPath, ".test") {
			out = append(out, p)
		}
	}
	return out
}

// loadErrors devolve os pacotes sem erro e os erros de carga e de tipo dos
// outros, sem repetição.
func loadErrors(roots []*packages.Package) (good []*packages.Package, errs []string) {
	seen := map[string]bool{}
	for _, p := range roots {
		if len(p.Errors) == 0 && !p.IllTyped {
			good = append(good, p)
			continue
		}
		for _, e := range p.Errors {
			if msg := e.Error(); !seen[msg] {
				seen[msg] = true
				errs = append(errs, p.ID+": "+msg)
			}
		}
		if len(p.Errors) == 0 {
			errs = append(errs, p.ID+": pacote mal tipado")
		}
	}
	return good, errs
}

// checkTypes é a falha fechada do item 11: sem o tipo Secret com o método
// Reveal ou sem o pacote do vocabulário, nada passa.
func checkTypes(roots []*packages.Package, c config) error {
	var secret, vocab *types.Package
	packages.Visit(roots, nil, func(p *packages.Package) {
		if p.Types == nil {
			return
		}
		if p.PkgPath == c.secretPkg {
			secret = p.Types
		}
		if p.PkgPath == c.vocabPkg {
			vocab = p.Types
		}
	})
	if vocab == nil {
		return fmt.Errorf("pacote do vocabulário %s ausente", c.vocabPkg)
	}
	if secret == nil {
		return fmt.Errorf("pacote do tipo %s.%s ausente", c.secretPkg, c.secretType)
	}
	tn, ok := secret.Scope().Lookup(c.secretType).(*types.TypeName)
	if !ok {
		return fmt.Errorf("tipo %s.%s ausente", c.secretPkg, c.secretType)
	}
	if types.NewMethodSet(types.NewPointer(tn.Type())).Lookup(secret, c.reveal) == nil {
		return fmt.Errorf("método %s.%s.%s ausente", c.secretPkg, c.secretType, c.reveal)
	}
	return nil
}

// analyze roda os lints e devolve os diagnósticos já escritos como linha
// "arquivo:linha:coluna: mensagem", com o arquivo relativo à raiz do módulo.
func analyze(j job, pkgs []*packages.Package) ([]string, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}
	g, err := checker.Analyze(j.analyzers, pkgs, nil)
	if err != nil {
		return nil, err
	}
	var lines []string
	var errs []error
	for _, act := range g.Roots {
		if act.Err != nil {
			errs = append(errs, fmt.Errorf("%s em %s: %w", act.Analyzer.Name, act.Package.ID, act.Err))
			continue
		}
		base := moduleDir(act.Package)
		for _, d := range act.Diagnostics {
			pos := act.Package.Fset.Position(d.Pos)
			lines = append(lines, fmt.Sprintf("%s:%d:%d: %s", relName(base, pos.Filename), pos.Line, pos.Column, d.Message))
		}
	}
	return lines, errors.Join(errs...)
}

func moduleDir(p *packages.Package) string {
	if p.Module != nil {
		return p.Module.Dir
	}
	return ""
}

// relName é o arquivo relativo à raiz do módulo, quando fica dentro dela.
func relName(base, name string) string {
	if base == "" {
		return name
	}
	r, err := filepath.Rel(base, name)
	if err != nil || r == ".." || strings.HasPrefix(r, "../") {
		return name
	}
	return filepath.ToSlash(r)
}
