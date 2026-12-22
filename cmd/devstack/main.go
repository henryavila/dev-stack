package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

// factory junta as três funções de um provider/* (escolha 1, opção B). Não exportado.
type factory struct {
	describe    func() provider.Descriptor
	newObserver func(host.ReadPorts) provider.Observer
	newApplier  func(host.Ports) provider.Applier
}

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

func run(args []string, stdout, stderr io.Writer) (code domain.ExitCode) {
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(stderr, "devstack: erro inesperado: %v\n", r)
			code = domain.ExitIncomplete
		}
	}()
	if len(args) == 0 {
		usage(stderr)
		return domain.ExitIncomplete
	}
	if args[0] != string(domain.CommandVersion) {
		_, _ = fmt.Fprintf(stderr, "devstack: comando desconhecido: %s\n", args[0])
		usage(stderr)
		return domain.ExitIncomplete
	}
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "saída em schema 1")
	if err := fs.Parse(args[1:]); err != nil {
		return domain.ExitIncomplete
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "devstack: argumento inesperado: %s\n", fs.Arg(0))
		usage(stderr)
		return domain.ExitIncomplete
	}
	var out *cli.Output
	if *asJSON {
		out = cli.NewJSON(stdout, domain.CommandVersion)
	} else {
		out = cli.NewText(stdout, domain.CommandVersion)
	}
	app.Version(buildInfo(), out.Emit)
	c, err := out.Close()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "devstack: %v\n", err)
		return domain.ExitIncomplete
	}
	return c
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "uso: devstack <comando> [flags]")
	_, _ = fmt.Fprintln(w, "comandos:")
	_, _ = fmt.Fprintln(w, "  version [--json]   mostra a versão do devstack")
}

func buildInfo() app.BuildInfo {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return app.BuildInfo{}
	}
	b := app.BuildInfo{Known: true, Version: bi.Main.Version}
	for _, s := range bi.Settings {
		if s.Key == "vcs.revision" {
			b.Revision = s.Value
		}
	}
	return b
}

func providers() []factory {
	return nil
}
