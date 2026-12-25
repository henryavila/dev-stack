// Command gatelint é o analisador próprio do gate (ADR 0024): roda sobre os
// pacotes do módulo, com os testes, os lints que dependem de tipo (L-AP2a,
// L-AP2b, L-PORT, L-CGO, L-AP5, L-SEC, L-PLAT, L-ABS, L-AP14, L-AP13 e
// L-TXT). Sai 0 sem diagnóstico, 1 com diagnóstico e 2 quando não
// conseguiu verificar. Uso: gatelint <padrão...>, como em gatelint ./...
package main

import (
	"io"
	"os"

	"golang.org/x/tools/go/analysis"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_ = emit(stderr, []string{"uso: gatelint <padrão de pacote...>"}, "")
		return exitIncomplete
	}
	c := defaultConfig()
	return lint(job{patterns: args, cfg: c, analyzers: analyzers(c), out: stdout, errOut: stderr})
}

// analyzers são todos os lints do gatelint, na ordem da tabela do ADR 0024.
func analyzers(c config) []*analysis.Analyzer {
	return []*analysis.Analyzer{
		newAP2a(c), newAP2b(c), newPort(c), newCgo(c), newAP5(c), newSec(c),
		newPlat(c), newAbs(c), newAP14(c), newAP13(c), newTxt(c),
	}
}
