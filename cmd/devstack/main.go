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
	// O git roda noutro grupo: o Ctrl-C do terminal não chega a ele. O primeiro
	// sinal cancela o contexto, e o Exec o encerra; o AfterFunc devolve o
	// comportamento padrão, e o segundo sinal encerra o devstack na hora.
	ctx, stop := signal.NotifyContext(context.Background(), interrupts()...)
	defer stop()
	context.AfterFunc(ctx, stop)
	return execute(ctx, c, inv, stdout, stderr)
}

// interrupts são os sinais que cancelam o comando. O SIGINT que o pai mandou
// ignorar ("comando &" num script) fica de fora: o Notify o religaria.
func interrupts() []os.Signal {
	out := []os.Signal{syscall.SIGTERM}
	if !signal.Ignored(os.Interrupt) {
		out = append(out, os.Interrupt)
	}
	return out
}

// execute roda o comando e fecha a saída.
func execute(ctx context.Context, c command, inv invocation, stdout, stderr io.Writer) domain.ExitCode {
	var out *cli.Output
	var emit func(domain.Event)
	if inv.asJSON {
		out = cli.NewJSON(escapedJSON{stdout}, c.name)
		emit = out.Emit
	} else {
		out = cli.NewText(stdout, c.name)
		emit = visible(out.Emit)
	}
	unverified := false
	c.run(ctx, inv, func(e domain.Event) {
		unverified = unverified || e.Item.State == domain.ItemUnverified
		emit(e)
	})
	// Um comando interrompido nunca sai 0, mesmo que tenha chegado ao fim.
	if ctx.Err() != nil && !unverified {
		emit(domain.Event{Kind: domain.EventItem, Item: domain.Item{
			ID: string(c.name), State: domain.ItemUnverified, Detail: "interrompido por um sinal",
		}})
	}
	code, err := out.Close()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "devstack: %v\n", err)
		return domain.ExitIncomplete
	}
	// Com --json, quem escreve é o Close, e o sinal pode chegar durante ele.
	if ctx.Err() != nil && code == domain.ExitOK {
		_, _ = fmt.Fprintln(stderr, "devstack: interrompido por um sinal")
		return domain.ExitIncomplete
	}
	return code
}
