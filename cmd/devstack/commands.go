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
	arg      string   // nome do argumento obrigatório; "" quando não há
	args     []string // idem, dos comandos em que ele não é uma pasta nem um arquivo
	many     bool     // o último de args pode se repetir
	optional bool     // o último de args pode faltar
	other    bool     // aceita --identity, com a senha do --passphrase-file
	project  bool     // aceita --project, que vale a pasta atual
	profile  bool     // aceita --profile; sem ele, vale a base
	ports    bool     // usa as portas do host e o estado
	identity bool     // mexe na identidade do cofre; o arg, se há, é um arquivo
	out      bool     // exige --out
	secret   bool     // aceita --passphrase-file
	vault    bool     // mexe no cofre de um projeto
	save     bool     // aceita --commit e --push
	item     bool     // aceita --item e --force
	adapter  bool     // precisa do adaptador de plataforma
	applies  bool     // muda o host: não morre no segundo sinal e, fora do vault, monta os Applier
	help     string
	run      func(context.Context, invocation, func(domain.Event))
}

// invocation é um comando pronto para rodar.
type invocation struct {
	dir      string // o argumento ou o --project; prepare a torna absoluta
	profile  string
	asJSON   bool
	out      string // o --out, como foi digitado
	args     []string
	other    string // o --identity
	passFile string // o --passphrase-file
	commit   bool
	push     bool
	item     string // o --item; "" são todos
	force    bool
	deps     app.ReadDeps
	vault    provider.Vault    // nil no comando que não usa o cofre
	identity provider.Identity // nil fora dos comandos identity e vault
	prompt   host.Prompt
	appliers map[domain.ResourceKind]provider.Applier // nil no comando que só lê
}

// commands é a tabela única de comandos.
func commands() []command {
	return slices.Concat([]command{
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
	}, identityCommands(), vaultCommands(), recipientsCommands())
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

// vaultCommands são os do cofre de um projeto, na tabela única.
func vaultCommands() []command {
	return []command{
		{
			name: domain.CommandVaultCapture, project: true, ports: true, vault: true, save: true, applies: true,
			help: "leva ao cofre o que mudou nos destinos do projeto; abre o $EDITOR e pergunta o commit e o push" + bySave,
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.VaultCapture(ctx, inv.full(), inv.save(), emit)
			},
		},
		{
			name: domain.CommandVaultEdit, project: true, ports: true, vault: true, save: true, applies: true,
			help: "muda no $EDITOR o que o cofre tem, sem olhar os destinos; pergunta o commit e o push",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.VaultEdit(ctx, inv.full(), inv.save(), emit)
			},
		},
		{
			name: domain.CommandVaultApply, project: true, ports: true, vault: true, item: true, applies: true,
			help: "grava os destinos do cofre de um projeto; o editado à mão só é trocado com --force, que guarda cópia",
			run: func(ctx context.Context, inv invocation, emit func(domain.Event)) {
				app.VaultApply(ctx, inv.full(), inv.dir, inv.item, inv.force, emit)
			},
		},
		{
			name: domain.CommandVaultStatus, project: true, ports: true, vault: true,
			help: "diz se cada item do cofre está aplicado, editado ou atrasado; sai 1 com rotação pendente; não usa a rede",
			run:  vaultStatus(domain.CommandVaultStatus),
		},
		{
			name: domain.CommandVaultList, project: true, ports: true, vault: true,
			help: "o mesmo que vault status",
			run:  vaultStatus(domain.CommandVaultList),
		},
	}
}

func vaultStatus(name domain.Command) func(context.Context, invocation, func(domain.Event)) {
	return func(ctx context.Context, inv invocation, emit func(domain.Event)) {
		app.VaultStatus(ctx, inv.full(), name, inv.dir, emit)
	}
}

func (inv invocation) save() app.VaultSave {
	return app.VaultSave{Dir: inv.dir, Commit: inv.commit, Push: inv.push}
}

// bySave é o aviso da ajuda.
const bySave = "; sem terminal, não abre o editor e só grava com --commit"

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
	for _, name := range c.args {
		parts = append(parts, "<"+name+">")
	}
	if c.optional {
		parts[len(parts)-1] = "[" + parts[len(parts)-1] + "]"
	}
	if c.many {
		parts[len(parts)-1] += "…"
	}
	if c.out {
		parts = append(parts, "--out <arquivo>")
	}
	if c.other {
		parts = append(parts, "[--identity <arquivo> [--passphrase-file <arquivo>]]")
	} else if c.secret {
		parts = append(parts, "[--passphrase-file <arquivo>]")
	}
	if c.project {
		parts = append(parts, "[--project <pasta>]")
	}
	if c.profile {
		parts = append(parts, "[--profile <nome>]")
	}
	if c.save {
		parts = append(parts, "[--commit [--push]]")
	}
	if c.item {
		parts = append(parts, "[--item <id>] [--force]")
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

// flags são as que o comando aceita, com o valor em inv.
func (c command) flags(inv *invocation) *flag.FlagSet {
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
	if c.other {
		flags.Func("identity", "arquivo de outra identidade", named(&inv.other, "o arquivo do --identity"))
	}
	if c.secret {
		flags.Func("passphrase-file", "arquivo da senha", named(&inv.passFile, "o arquivo da senha"))
	}
	if c.save {
		flags.BoolVar(&inv.commit, "commit", false, "faz o commit sem perguntar")
		flags.BoolVar(&inv.push, "push", false, "envia sem perguntar")
	}
	if c.item {
		flags.Func("item", "um item só", named(&inv.item, "o item do --item"))
		flags.BoolVar(&inv.force, "force", false, "troca o editado à mão, com cópia")
	}
	return flags
}

// parse lê as flags e o argumento, em qualquer ordem.
func parse(c command, args []string) (invocation, error) {
	var inv invocation
	flags := c.flags(&inv)
	positional, err := interleaved(flags, args)
	if err != nil && (c.identity || c.vault) && !errors.Is(err, flag.ErrHelp) {
		err = blame(flags, err)
	}
	if err == nil {
		err = inv.place(c, positional)
	}
	if err != nil {
		return inv, err
	}
	switch {
	case c.out && inv.out == "":
		return inv, errors.New("falta --out <arquivo>")
	case inv.push && !inv.commit:
		return inv, errors.New("--push só vale com --commit")
	case c.other && inv.passFile != "" && inv.other == "":
		return inv, errors.New("--passphrase-file só vale com --identity")
	case (c.project || c.arg != "") && inv.dir == "": // uma variável de shell vazia não pode virar a pasta atual
		return inv, errors.New("caminho vazio")
	// Sem valor, o flag engole a flag seguinte: "--project --json".
	case c.project && strings.HasPrefix(inv.dir, "-") && (c.identity || c.vault):
		return inv, errors.New("o valor de --project parece uma flag; para uma pasta assim, comece por ./")
	case c.project && strings.HasPrefix(inv.dir, "-"):
		return inv, fmt.Errorf("--project %q parece uma flag; para uma pasta assim, use ./%s", inv.dir, inv.dir)
	}
	return inv, nil
}

// blame diz a flag do erro sem o que foi digitado, que o flag repete e pode ser uma senha.
func blame(flags *flag.FlagSet, err error) error {
	why, said := errors.New("flag desconhecida"), strings.ReplaceAll(err.Error(), " for flag -", " for -")+"\n"
	flags.VisitAll(func(f *flag.Flag) {
		if strings.Contains(said, `" for -`+f.Name+":") || strings.Contains(said, "needs an argument: -"+f.Name+"\n") {
			why = fmt.Errorf("--%s sem valor ou com valor inválido", f.Name)
		}
	})
	return why
}

// place confere os argumentos e os põe no lugar.
func (inv *invocation) place(c command, positional []string) error {
	names := c.args
	if c.arg != "" {
		names = []string{c.arg}
	}
	switch {
	case len(positional) > len(names) && !c.many:
		// O texto pode ser a senha, ou uma identidade colada no lugar da chave pública.
		if c.identity || c.vault {
			return errors.New("argumento inesperado: há um argumento a mais, que não é mostrado porque pode ser um segredo")
		}
		return fmt.Errorf("argumento inesperado: %q", positional[len(names)])
	case len(positional) < len(names) && (!c.optional || len(positional) < len(names)-1):
		return fmt.Errorf("falta o argumento <%s>", names[len(positional)])
	case c.arg != "":
		inv.dir = positional[0]
	case slices.Contains(positional, ""):
		return errors.New("argumento vazio")
	default:
		inv.args = positional
	}
	return nil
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
	_, _ = fmt.Fprint(w, "uso: devstack <comando> [flags]\ncomandos:\n")
	for _, c := range commands() {
		_, _ = fmt.Fprintf(w, "  %s\n      %s\n", c.synopsis(), c.help)
	}
}

// docMarkdown é o docs/cli.md, gerado da tabela (ADR 0011).
func docMarkdown() string {
	var b strings.Builder
	b.WriteString("# CLI do devstack\n\nGerado da tabela de comandos de `cmd/devstack`. Não edite à mão: " +
		"`go test ./cmd/devstack -run TestDocCLI -update`.\n\n" +
		"| Comando | O que faz |\n|---|---|\n")
	for _, c := range commands() {
		fmt.Fprintf(&b, "| `devstack %s` | %s |\n", c.synopsis(), c.help)
	}
	b.WriteString("\n`--project` vale a pasta atual quando falta. `--profile` escolhe um perfil do projeto; " +
		"sem ele, vale a base. A senha da identidade vem do terminal ou de `--passphrase-file`, um arquivo 0600, " +
		"e nunca de argumento nem do ambiente. No `vault`, `--commit` e `--push` respondem sim às perguntas, " +
		"e `--item` é o nome do item, com ou sem o projeto na frente. " +
		"Os verbos de recipients e o rotated valem para o cofre inteiro do projeto da pasta; `--identity` abre com outra identidade, " +
		"a de recuperação, e o id do rotated que termina em barra vale por prefixo. O editor é o `$EDITOR`, ou o nano. `--json` escreve o " +
		"[schema 1](schema/output-1.schema.json).\n\n" +
		"Códigos de saída: 0, verificado e como o desejado; 1, achou falha; " +
		"2, incompleto (também o erro de uso, com a mensagem só no stderr).\n")
	return b.String()
}
