package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

func main() {
	// Sem isto, o Go morre por SIGPIPE quando o leitor do stdout fecha; com o
	// sinal tratado, a escrita falha e o comando sai 2. O Notify, ao contrário
	// do Ignore, não passa o sinal ignorado aos filhos.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(int(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) (code domain.ExitCode) {
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(stderr, "devstack: erro inesperado: %v\n", r)
			code = domain.ExitIncomplete
		}
	}()
	c, rest, ok := lookup(args)
	if !ok {
		if len(args) > 0 {
			_, _ = fmt.Fprintf(stderr, "devstack: comando desconhecido: %q\n", args[0])
		}
		usage(stderr)
		return domain.ExitIncomplete
	}
	// Erro de uso ou de montagem: mensagem só no stderr, também com --json
	// (ADR 0006, item 13).
	inv, err := parse(c, rest)
	if err != nil {
		// A mensagem repete o argumento digitado.
		_, _ = fmt.Fprintf(stderr, "devstack: %s\n", escape(err.Error()))
		usage(stderr)
		return domain.ExitIncomplete
	}
	if err := prepare(c, &inv, readEnvironment(getenv)); err != nil {
		_, _ = fmt.Fprintf(stderr, "devstack: %s\n", escape(err.Error()))
		return domain.ExitIncomplete
	}
	return execute(c, inv, stdout, stderr)
}

// execute roda o comando e fecha a saída.
func execute(c command, inv invocation, stdout, stderr io.Writer) domain.ExitCode {
	var out *cli.Output
	var emit func(domain.Event)
	if inv.asJSON {
		out = cli.NewJSON(escapedJSON{stdout}, c.name)
		emit = out.Emit
	} else {
		out = cli.NewText(stdout, c.name)
		emit = visible(out.Emit)
	}
	c.run(context.Background(), inv, emit)
	code, err := out.Close()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "devstack: %v\n", err)
		return domain.ExitIncomplete
	}
	return code
}
