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
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// command descreve um comando: dele saem o parse, o usage e o docs/cli.md.
type command struct {
	name     domain.Command
	arg      string // nome do argumento obrigatório; "" quando não há
	project  bool   // aceita --project, que vale a pasta atual
	profile  bool   // aceita --profile; sem ele, vale a base
	ports    bool   // usa as portas do host e o estado
	identity bool   // mexe na identidade do cofre; o arg, se há, é um arquivo
	out      bool   // exige --out
	secret   bool   // aceita --passphrase-file
	adapter  bool   // precisa do adaptador de plataforma
	applies  bool   // muda o host: monta os Applier e não morre no segundo sinal
	help     string
	run      func(context.Context, invocation, func(domain.Event))
}

// invocation é um comando pronto para rodar.
type invocation struct {
	dir      string // o argumento ou o --project; prepare a torna absoluta
	profile  string
	asJSON   bool
	out      string // o --out, como foi digitado
	passFile string // o --passphrase-file
	deps     app.ReadDeps
	vault    provider.Vault    // nil no comando que não aplica
	identity provider.Identity // nil fora dos comandos identity
	prompt   host.Prompt
	appliers map[domain.ResourceKind]provider.Applier // nil no comando que só lê
}

// commands é a tabela única de comandos.
func commands() []command {
	return append([]command{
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
				app.Install(ctx, inv.full(), emit)
			},
		},
	}, identityCommands()...)
}

// identityCommands são os da identidade do cofre, na tabela única.
func identityCommands() []command {
	return []command{
		{
			name: domain.CommandIdentityNew, ports: true, identity: true, out: true, secret: true,
			help: "cria a identidade do cofre e grava em --out a cópia cifrada; pede a senha duas vezes, sem eco" + byFile,
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.IdentityNew(ctx, inv.full(), inv.out, inv.passFile, emit)
			},
		},
		{
			name: domain.CommandIdentityImport, arg: "arquivo", ports: true, identity: true, secret: true,
			help: "instala nesta máquina a identidade de um arquivo 0600 do identity new; pede a senha uma vez" + byFile,
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.IdentityImport(ctx, inv.full(), inv.dir, inv.passFile, emit)
			},
		},
		{
			name: domain.CommandIdentityShow, ports: true, identity: true,
			help: "mostra a chave pública da identidade desta máquina",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.IdentityShow(ctx, inv.full(), emit)
			},
		},
	}
}

// byFile é o aviso da ajuda: o terminal recusa o que só um arquivo leva.
const byFile = " (senha com várias linhas ou caractere de controle só por --passphrase-file, um arquivo 0600)"

// full são as dependências do caso de uso que muda o host.
func (inv invocation) full() app.Deps {
	return app.Deps{
		ReadDeps: inv.deps, Appliers: inv.appliers, Vault: inv.vault, Identity: inv.identity, Prompt: inv.prompt,
	}
}

// synopsis é a linha de uso do comando.
func (c command) synopsis() string {
	parts := []string{string(c.name)}
	if c.arg != "" {
		parts = append(parts, "<"+c.arg+">")
	}
	if c.out {
		parts = append(parts, "--out <arquivo>")
	}
	if c.secret {
		parts = append(parts, "[--passphrase-file <arquivo>]")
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
		flags.Func("profile", "perfil do projeto", named(&inv.profile, "o nome do perfil"))
	}
	if c.out {
		flags.Func("out", "cópia cifrada", named(&inv.out, "o arquivo do --out"))
	}
	if c.secret {
		flags.Func("passphrase-file", "arquivo da senha", named(&inv.passFile, "o arquivo da senha"))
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
	if c.out && inv.out == "" {
		return inv, errors.New("falta --out <arquivo>")
	}
	// Uma variável de shell vazia não pode virar a pasta atual.
	if (c.project || c.arg != "") && inv.dir == "" {
		return inv, errors.New("caminho vazio")
	}
	// Sem valor, o flag engole a flag seguinte: "--project --json".
	if c.project && strings.HasPrefix(inv.dir, "-") {
		return inv, fmt.Errorf("--project %q parece uma flag; para uma pasta assim, use ./%s", inv.dir, inv.dir)
	}
	return inv, nil
}

// named guarda o valor da flag e recusa o vazio e o que parece outra flag.
func named(into *string, what string) func(string) error {
	return func(value string) error {
		if value == "" || strings.HasPrefix(value, "-") {
			return errors.New("falta " + what)
		}
		*into = value
		return nil
	}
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
		"sem ele, vale a base. A senha da identidade vem do terminal ou de `--passphrase-file`, um arquivo 0600, " +
		"e nunca de argumento nem do ambiente. `--json` escreve o " +
		"[schema 1](schema/output-1.schema.json).\n\n")
	b.WriteString("Códigos de saída: 0, verificado e como o desejado; 1, achou falha; " +
		"2, incompleto (também o erro de uso, com a mensagem só no stderr).\n")
	return b.String()
}
