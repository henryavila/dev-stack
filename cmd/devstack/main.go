package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

func main() {
	// Sem isto, o Go morre por SIGPIPE quando o leitor do stdout fecha; com o
	// sinal tratado, a escrita falha e o comando sai 2. O Notify, ao contrário
	// do Ignore, não passa o sinal ignorado aos filhos.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(int(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) domain.ExitCode {
	ad := platformAdapter(real.NewFS().ReadOnly(), runtime.GOOS)
	return runWith(providers(), ad, args, getenv, stdout, stderr)
}

// runWith recebe o registro de providers e o adaptador: os testes passam os deles.
func runWith(
	fs []factory, ad *adapter, args []string, getenv func(string) string, stdout, stderr io.Writer,
) (code domain.ExitCode) {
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
	if c.adapter && ad == nil {
		// Antes do prepare: nem o HOME nem a pasta do projeto contam.
		c.run, c.ports = unsupported(c.name), false
	}
	if err := prepare(c, fs, ad, &inv, readEnvironment(getenv)); err != nil {
		_, _ = fmt.Fprintf(stderr, "devstack: %s\n", escape(err.Error()))
		return domain.ExitIncomplete
	}
	// Os processos rodam noutro grupo: o Ctrl-C do terminal não chega a eles. O
	// primeiro sinal cancela o contexto, e o Exec os encerra.
	ctx, stop := signal.NotifyContext(context.Background(), interrupts()...)
	defer stop()
	defer onInterrupt(ctx, c, stop, stderr)()
	return execute(ctx, c, inv, stdout, stderr)
}

// interrupts são os sinais que cancelam o comando, também o do terminal que
// fechou. O que o pai mandou ignorar ("comando &" num script, nohup) fica de
// fora: o Notify o religaria.
func interrupts() []os.Signal {
	out := []os.Signal{syscall.SIGTERM}
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGHUP} {
		if !signal.Ignored(sig) {
			out = append(out, sig)
		}
	}
	return out
}

// onInterrupt diz o que fazer no primeiro sinal; a função devolvida espera o
// aviso sair. No comando que só lê, o segundo sinal encerra o devstack na hora.
// No que aplica, não: morrer soltaria a trava com a ação ainda mudando o host.
// escolha do executor: ali, só o SIGKILL e o SIGQUIT o encerram antes.
func onInterrupt(ctx context.Context, c command, stop func(), stderr io.Writer) (wait func()) {
	if !c.applies {
		context.AfterFunc(ctx, stop)
		return func() {}
	}
	warned := make(chan struct{})
	forget := context.AfterFunc(ctx, func() {
		defer close(warned)
		_, _ = fmt.Fprintln(stderr, "devstack: interrompido; esperando a ação em andamento terminar "+
			"(um comando de root pode ir até o limite dele)")
	})
	return func() {
		if !forget() {
			<-warned
		}
	}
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
