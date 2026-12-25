package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

const (
	cleanPkg  = "package app\n\nfunc A() int { return 1 }\n"
	dirtyPkg  = "package app\n\nvar x int\n\nfunc A() int { return x }\n"
	brokenPkg = "package app\n\nfunc A() int { return undefined }\n"
	appTest   = "package app\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { _ = A() }\n"
)

func TestDriverCodes(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		code  int
		out   string
		err   string
	}{
		{"sem achado", map[string]string{"internal/app/a.go": cleanPkg}, exitOK, "", ""},
		{"achado", map[string]string{"internal/app/a.go": dirtyPkg}, exitFound, "internal/app/a.go:3:5: [L-AP2a] variável de pacote x", ""},
		{"erro de tipo", map[string]string{"internal/app/a.go": brokenPkg}, exitIncomplete, "", "undefined: undefined"},
		{"erro de sintaxe", map[string]string{"internal/app/a.go": "package app\n\nfunc {\n"}, exitIncomplete, "", "internal/app"},
		{"erro num pacote e achado noutro", map[string]string{
			"internal/app/a.go": brokenPkg, "internal/ui/u.go": strings.Replace(dirtyPkg, "package app", "package ui", 1),
		}, exitIncomplete, "internal/ui/u.go:3:5: [L-AP2a]", "undefined: undefined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runDriver(t, tc.files, analyzers(fixtureConfig())...)
			if r.code != tc.code || !strings.Contains(r.out, tc.out) || !strings.Contains(r.err, tc.err) {
				t.Errorf("código %d, quero %d\nsaída:\n%s\nerro:\n%s", r.code, tc.code, r.out, r.err)
			}
			if tc.out == "" && r.out != "" {
				t.Errorf("saída inesperada:\n%s", r.out)
			}
		})
	}
}

// No pacote com erro, os lints não rodam: só o erro sai.
func TestDriverErrorHidesSamePackage(t *testing.T) {
	r := runDriver(t, map[string]string{
		"internal/app/a.go": dirtyPkg, "internal/app/b.go": "package app\n\nfunc B() int { return undefined }\n",
	}, analyzers(fixtureConfig())...)
	if r.code != exitIncomplete || r.out != "" || !strings.Contains(r.err, "undefined: undefined") {
		t.Errorf("código %d, saída %q, erro %q", r.code, r.out, r.err)
	}
}

// O achado num arquivo de p sai uma vez, embora p e p [p.test] o repitam.
func TestDriverDedup(t *testing.T) {
	r := runDriver(t, map[string]string{"internal/app/a.go": dirtyPkg, "internal/app/a_test.go": appTest},
		analyzers(fixtureConfig())...)
	if r.code != exitFound || strings.Count(r.out, "variável de pacote x") != 1 {
		t.Errorf("código %d, saída:\n%s", r.code, r.out)
	}
}

// pkgNames acusa, em cada pacote, o caminho dele: mostra quais pacotes o
// driver entrega aos lints.
func pkgNames() *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "pkgnames",
		Doc:  "acusa o caminho de cada pacote",
		Run: func(pass *analysis.Pass) (any, error) {
			pass.Reportf(pass.Files[0].Package, "pacote %s", pass.Pkg.Path())
			return nil, nil
		},
	}
}

// O main gerado pelo go test (<pkg>.test) fica fora; p, p [p.test] e o
// pacote de teste externo entram.
func TestDriverDropsTestMain(t *testing.T) {
	r := runDriver(t, map[string]string{
		"internal/app/a.go": cleanPkg, "internal/app/a_test.go": appTest,
		"internal/app/x_test.go": "package app_test\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {}\n",
	}, pkgNames())
	if r.code != exitFound || strings.Contains(r.out, ".test") ||
		!strings.Contains(r.out, "pacote example.com/m/internal/app\n") ||
		!strings.Contains(r.out, "pacote example.com/m/internal/app_test\n") {
		t.Errorf("código %d, saída:\n%s", r.code, r.out)
	}
}

// Falha fechada (ADR 0024, item 11): sem o Secret, sem o Reveal ou sem o
// pacote do vocabulário, nada é verificado e sai 2.
func TestDriverFailsClosed(t *testing.T) {
	cases := []struct{ name, domain, err string }{
		{"sem domain", "", "pacote do vocabulário"},
		{"sem Secret", "package domain\n\ntype Effect string\n", "tipo example.com/m/internal/domain.Secret ausente"},
		{"sem Reveal", "package domain\n\ntype Secret struct{}\n", "método example.com/m/internal/domain.Secret.Reveal ausente"},
		{"Reveal sem ser método", "package domain\n\ntype Secret struct{}\n\nfunc Reveal(Secret) []byte { return nil }\n", "Reveal ausente"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeModule(t, map[string]string{"internal/app/a.go": dirtyPkg, "internal/domain/domain.go": tc.domain})
			if tc.domain == "" {
				if err := os.RemoveAll(filepath.Join(dir, "internal", "domain")); err != nil {
					t.Fatal(err)
				}
			}
			r := runDriverIn(t, dir, fixtureConfig(), analyzers(fixtureConfig())...)
			if r.code != exitIncomplete || r.out != "" || !strings.Contains(r.err, tc.err) {
				t.Errorf("código %d, saída %q, erro %q", r.code, r.out, r.err)
			}
		})
	}
}

func TestRunWithoutArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != exitIncomplete || !strings.Contains(errOut.String(), "uso:") {
		t.Errorf("código %d, erro %q", code, errOut.String())
	}
}
