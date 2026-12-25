package main

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

// Os testes montam módulos de mentira em t.TempDir(): nenhuma fixture que
// viola o gate é versionada (ADR 0024, item 12).
const fixtureModule = "example.com/m"

func fixtureConfig() config {
	return newConfig(fixtureModule, nil)
}

// fakeDomain é o domain de mentira: o Secret com Reveal e dois
// vocabulários, um de base string e um de base inteira.
func fakeDomain() map[string]string {
	return map[string]string{
		"internal/domain/domain.go": `package domain

type Secret struct{ v []byte }

func NewSecret(v []byte) Secret { return Secret{v: append([]byte(nil), v...)} }

func (s Secret) Reveal() []byte { return append([]byte(nil), s.v...) }

type Effect string

const EffectRead Effect = "read"

type ExitCode int

const ExitOK ExitCode = 0

type Action struct{ Effect Effect }
`,
	}
}

// writeModule grava go.mod, o domain de mentira e os arquivos dados.
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := fakeDomain()
	all["go.mod"] = "module " + fixtureModule + "\n\ngo 1.27\n"
	maps.Copy(all, files)
	for name, src := range all {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// checkLint roda o lint pelo analysistest: cada // want tem de sair e nada
// além deles.
func checkLint(t *testing.T, a *analysis.Analyzer, files map[string]string) {
	t.Helper()
	analysistest.Run(t, writeModule(t, files), a, "./...")
}

// result é a saída do driver numa rodada.
type result struct {
	code int
	out  string
	err  string
}

// runDriver roda o driver do gatelint, com os lints dados, sobre o módulo.
func runDriver(t *testing.T, files map[string]string, as ...*analysis.Analyzer) result {
	t.Helper()
	return runDriverIn(t, writeModule(t, files), fixtureConfig(), as...)
}

func runDriverIn(t *testing.T, dir string, c config, as ...*analysis.Analyzer) result {
	t.Helper()
	var out, errOut bytes.Buffer
	code := lint(job{dir: dir, patterns: []string{"./..."}, cfg: c, analyzers: as, out: &out, errOut: &errOut})
	return result{code: code, out: out.String(), err: errOut.String()}
}
