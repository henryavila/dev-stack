package main

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider/vault"
	"github.com/henryavila/dev-stack/internal/state"
)

// environment é o que o devstack lê do ambiente (ADR 0026, item 8).
type environment struct {
	path, home, stateHome, dataHome, cacheHome, user, lang string

	editor []string // programa e argumentos, separados por espaço
	term   string   // só o editor recebe
	agent  string   // o soquete do agente de chaves; só o git commit recebe
}

func readEnvironment(getenv func(string) string) environment {
	return environment{
		path: getenv("PATH"), home: getenv("HOME"), stateHome: getenv("XDG_STATE_HOME"),
		dataHome: getenv("XDG_DATA_HOME"), cacheHome: getenv("XDG_CACHE_HOME"),
		user: getenv("USER"), lang: getenv("LANG"),
		editor: strings.Fields(cmp.Or(strings.TrimSpace(getenv("EDITOR")), "nano")), term: getenv("TERM"),
		agent: getenv(agentVar),
	}
}

const agentVar = "SSH_AUTH_SOCK"

// vaultExec dá o TERM só ao processo que herda o terminal, e o agente de chaves só ao
// commit, que a pessoa pode assinar com ele: nos outros, o ambiente é uma lista
// fechada (ADR 0026, item 8).
type vaultExec struct {
	host.Exec
	term, agent string
}

func (e vaultExec) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if c.TTY && e.term != "" {
		c.Env = append(slices.Clone(c.Env), "TERM="+e.term)
	}
	if e.agent != "" && c.Argv[0] == "git" && slices.Contains(c.Argv, "commit") {
		c.Env = append(slices.Clone(c.Env), agentVar+"="+e.agent)
	}
	return e.Exec.Run(ctx, c)
}

// execEnv é o ambiente base dos processos: só o que foi lido, mais LC_ALL.
// Nenhuma GIT_* passa. O PATH começa pela pasta bin dos dados do devstack: o
// que ele instala vence o do sistema.
func (e environment) execEnv() []string {
	var out []string
	path := e.path
	if data, err := e.dataRoot(); err == nil {
		path = strings.TrimSuffix(filepath.Join(data, "bin")+string(filepath.ListSeparator)+path,
			string(filepath.ListSeparator))
	}
	for _, v := range [][2]string{
		{"PATH", path},
		{"HOME", e.home},
		{"XDG_STATE_HOME", e.stateHome},
		{"XDG_DATA_HOME", e.dataHome},
		{"XDG_CACHE_HOME", e.cacheHome},
		{"USER", e.user},
		{"LANG", e.lang},
	} {
		if v[1] != "" {
			out = append(out, v[0]+"="+v[1])
		}
	}
	return append(out, "LC_ALL=C.UTF-8")
}

// stateRoot é $XDG_STATE_HOME/devstack ou $HOME/.local/state/devstack.
func (e environment) stateRoot() (string, error) {
	return e.root(e.stateHome, ".local", "state")
}

// dataRoot é $XDG_DATA_HOME/devstack ou $HOME/.local/share/devstack.
func (e environment) dataRoot() (string, error) {
	return e.root(e.dataHome, ".local", "share")
}

// root é a pasta devstack dentro de base ou, sem ela, dentro da padrão do HOME.
// Caminho relativo em XDG_* é ignorado, como manda o XDG.
func (e environment) root(base string, standard ...string) (string, error) {
	if !filepath.IsAbs(e.home) {
		return "", errors.New("HOME vazio ou relativo: não há onde guardar o estado")
	}
	if !filepath.IsAbs(base) {
		base = filepath.Join(append([]string{e.home}, standard...)...)
	}
	return filepath.Join(base, "devstack"), nil
}

// prepare monta as portas reais e resolve a pasta, quando o comando as usa.
// Montar não toca no disco.
func prepare(c command, fs []factory, ad *adapter, inv *invocation, env environment) error {
	if !c.ports {
		return nil
	}
	root, err := env.stateRoot()
	if err != nil {
		return err
	}
	data, err := env.dataRoot()
	if err != nil {
		return err
	}
	fsys, clock := real.NewFS(), real.NewClock()
	run := real.NewExec(env.execEnv())
	lock := real.NewLock(filepath.Join(root, "lock"))
	inv.deps = app.ReadDeps{
		FS:        fsys.ReadOnly(),
		Git:       real.NewReadExec(run, app.GitObservations()),
		Store:     state.New(root, fsys, lock, clock),
		Observers: observers(fs, host.ReadPorts{FS: fsys.ReadOnly(), Clock: clock, Data: data, Home: env.home}, run, ad),
		Version:   buildInfo().Version,
	}
	rw := host.Ports{FS: fsys, Exec: run, Clock: clock, Data: data, Home: env.home}
	if c.applies && !c.vault {
		inv.appliers = appliers(fs, rw, ad)
	}
	if c.identity || c.vault {
		inv.identity, inv.prompt = vault.NewIdentity(rw), real.NewPrompt()
	}
	if c.applies || c.vault {
		rw.Prompt, rw.Exec = inv.prompt, vaultExec{run, env.term, env.agent}
		inv.vault = vault.NewVault(rw, env.editor)
	}
	// O arquivo do identity fica como foi digitado: resolvê-lo seguiria o link.
	if inv.dir != "" && !c.identity {
		inv.dir, err = resolveDir(inv.dir)
	}
	return err
}

// resolveDir devolve o caminho físico e absoluto: a mesma pasta, por atalho ou
// com barra no fim, é um registro só. O que o sistema não resolve volta como foi
// digitado, para o caso de uso recusar: limpo pelo texto, "atalho/.." viraria
// outra pasta.
func resolveDir(typed string) (string, error) {
	dir := typed
	if !filepath.IsAbs(dir) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		// Sem Join, que limpa: um ".." depois de um atalho é do destino dele.
		dir = wd + string(filepath.Separator) + dir
	}
	// O EvalSymlinks resolve o ".." sozinho e atravessaria uma pasta sem
	// permissão; o Stat pergunta ao sistema o caminho como foi digitado.
	if _, err := os.Stat(dir); err != nil {
		return typed, nil
	}
	if physical, err := filepath.EvalSymlinks(dir); err == nil {
		return physical, nil
	}
	return typed, nil
}
