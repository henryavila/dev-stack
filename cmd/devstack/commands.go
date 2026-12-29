package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
)

// command descreve um comando: dele saem o parse, o usage e o docs/cli.md.
type command struct {
	name    domain.Command
	arg     string // nome do argumento obrigatório; "" quando não há
	project bool   // aceita --project, que vale a pasta atual
	profile bool   // aceita --profile; sem ele, vale a base
	ports   bool   // usa as portas do host e o estado
	adapter bool   // precisa do adaptador de plataforma
	applies bool   // muda o host: monta os Applier e não morre no segundo sinal
	help    string
	run     func(context.Context, invocation, func(domain.Event))
}

// invocation é um comando pronto para rodar.
type invocation struct {
	dir      string // o argumento ou o --project; prepare a torna absoluta
	profile  string
	asJSON   bool
	deps     app.ReadDeps
	appliers map[domain.ResourceKind]provider.Applier // nil no comando que só lê
}

// commands é a tabela única de comandos.
func commands() []command {
	return []command{
		{
			name: domain.CommandVersion, help: "mostra a versão do devstack",
			run: func(_ context.Context, _ invocation, emit func(domain.Event)) {
				app.Version(buildInfo(), emit)
			},
		},
		{
			name: domain.CommandValidate, project: true, ports: true,
			help: "confere o devstack.toml e o devstack.lock de um projeto, sem escrever nada",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.Validate(ctx, inv.deps, inv.dir, emit)
			},
		},
		{
			name: domain.CommandProjectAdd, arg: "pasta", ports: true,
			help: "valida e registra o projeto da pasta",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.ProjectAdd(ctx, inv.deps, inv.dir, emit)
			},
		},
		{
			name: domain.CommandProjectList, ports: true, help: "lista os projetos registrados",
			run: func(_ context.Context, inv invocation, emit func(domain.Event)) {
				app.ProjectList(inv.deps, emit)
			},
		},
		{
			name: domain.CommandCheck, project: true, profile: true, ports: true, adapter: true,
			help: "compara o host com o que um projeto pede e, em prod, o devstack com o devstack.lock, sem mudar nada",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.Check(ctx, inv.deps, app.CheckInput{Dir: inv.dir, Profile: inv.profile}, emit)
			},
		},
		{
			name: domain.CommandInstall, ports: true, adapter: true, applies: true,
			help: "leva o host ao que os projetos registrados pedem; mostra o plano antes",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.Install(ctx, app.Deps{ReadDeps: inv.deps, Appliers: inv.appliers}, emit)
			},
		},
	}
}

// synopsis é a linha de uso do comando.
func (c command) synopsis() string {
	parts := []string{string(c.name)}
	if c.arg != "" {
		parts = append(parts, "<"+c.arg+">")
	}
	if c.project {
		parts = append(parts, "[--project <pasta>]")
	}
	if c.profile {
		parts = append(parts, "[--profile <nome>]")
	}
	return strings.Join(append(parts, "[--json]"), " ")
}

// lookup acha o comando pelo nome inteiro, de uma ou duas palavras, e devolve o
// resto dos argumentos.
func lookup(args []string) (command, []string, bool) {
	for _, c := range commands() {
		words := strings.Split(string(c.name), " ")
		if len(args) >= len(words) && slices.Equal(args[:len(words)], words) {
			return c, args[len(words):], true
		}
	}
	return command{}, nil, false
}

// parse lê as flags e o argumento, em qualquer ordem.
func parse(c command, args []string) (invocation, error) {
	var inv invocation
	flags := flag.NewFlagSet(string(c.name), flag.ContinueOnError)
	flags.SetOutput(io.Discard) // o run escreve o erro e o usage uma vez
	flags.BoolVar(&inv.asJSON, "json", false, "saída em schema 1")
	if c.project {
		flags.StringVar(&inv.dir, "project", ".", "pasta do projeto")
	}
	if c.profile {
		// Func, e não StringVar: a flag vazia não pode virar a base em silêncio.
		flags.Func("profile", "perfil do projeto", func(name string) error {
			if name == "" || strings.HasPrefix(name, "-") {
				return errors.New("falta o nome do perfil")
			}
			inv.profile = name
			return nil
		})
	}
	positional, err := interleaved(flags, args)
	if err != nil {
		return inv, err
	}
	want := 0
	if c.arg != "" {
		want = 1
	}
	switch {
	case len(positional) > want:
		return inv, fmt.Errorf("argumento inesperado: %q", positional[want])
	case len(positional) < want:
		return inv, fmt.Errorf("falta o argumento <%s>", c.arg)
	case want == 1:
		inv.dir = positional[0]
	}
	// Uma variável de shell vazia não pode virar a pasta atual.
	if (c.project || c.arg != "") && inv.dir == "" {
		return inv, errors.New("pasta vazia")
	}
	// Sem valor, o flag engole a flag seguinte: "--project --json".
	if c.project && strings.HasPrefix(inv.dir, "-") {
		return inv, fmt.Errorf("--project %q parece uma flag; para uma pasta assim, use ./%s", inv.dir, inv.dir)
	}
	return inv, nil
}

// interleaved aceita flags depois do argumento, que o flag não lê sozinho.
// Depois de "--", tudo é argumento.
func interleaved(flags *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		rest := flags.Args()
		if read := len(args) - len(rest); read > 0 && args[read-1] == "--" {
			return append(positional, rest...), nil
		}
		if len(rest) == 0 {
			return positional, nil
		}
		positional, args = append(positional, rest[0]), rest[1:]
	}
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "uso: devstack <comando> [flags]")
	_, _ = fmt.Fprintln(w, "comandos:")
	for _, c := range commands() {
		_, _ = fmt.Fprintf(w, "  %s\n      %s\n", c.synopsis(), c.help)
	}
}

// docMarkdown é o docs/cli.md, gerado da tabela (ADR 0011).
func docMarkdown() string {
	var b strings.Builder
	b.WriteString("# CLI do devstack\n\n")
	b.WriteString("Gerado da tabela de comandos de `cmd/devstack`. Não edite à mão: " +
		"`go test ./cmd/devstack -run TestDocCLI -update`.\n\n")
	b.WriteString("| Comando | O que faz |\n|---|---|\n")
	for _, c := range commands() {
		fmt.Fprintf(&b, "| `devstack %s` | %s |\n", c.synopsis(), c.help)
	}
	b.WriteString("\n`--project` vale a pasta atual quando falta. `--profile` escolhe um perfil do projeto; " +
		"sem ele, vale a base. `--json` escreve o " +
		"[schema 1](schema/output-1.schema.json).\n\n")
	b.WriteString("Códigos de saída: 0, verificado e como o desejado; 1, achou falha; " +
		"2, incompleto (também o erro de uso, com a mensagem só no stderr).\n")
	return b.String()
}
