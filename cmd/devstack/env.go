package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/state"
)

// environment é o que o devstack lê do ambiente (ADR 0026, item 8).
type environment struct {
	path, home, stateHome, dataHome, cacheHome, user, lang string
}

func readEnvironment(getenv func(string) string) environment {
	return environment{
		path: getenv("PATH"), home: getenv("HOME"), stateHome: getenv("XDG_STATE_HOME"),
		dataHome: getenv("XDG_DATA_HOME"), cacheHome: getenv("XDG_CACHE_HOME"),
		user: getenv("USER"), lang: getenv("LANG"),
	}
}

// execEnv é o ambiente base dos processos: só o que foi lido, mais LC_ALL.
// Nenhuma GIT_* passa.
func (e environment) execEnv() []string {
	var out []string
	for _, v := range [][2]string{
		{"PATH", e.path},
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

// stateRoot é $XDG_STATE_HOME/devstack ou $HOME/.local/state/devstack. Caminho
// relativo em XDG_STATE_HOME é ignorado, como manda o XDG.
func (e environment) stateRoot() (string, error) {
	if !filepath.IsAbs(e.home) {
		return "", errors.New("HOME vazio ou relativo: não há onde guardar o estado")
	}
	base := e.stateHome
	if !filepath.IsAbs(base) {
		base = filepath.Join(e.home, ".local", "state")
	}
	return filepath.Join(base, "devstack"), nil
}

// prepare monta as portas reais e resolve a pasta, quando o comando as usa.
// Montar não toca no disco.
func prepare(c command, inv *invocation, env environment) error {
	if !c.ports {
		return nil
	}
	root, err := env.stateRoot()
	if err != nil {
		return err
	}
	fsys := real.NewFS()
	lock := real.NewLock(filepath.Join(root, "lock"))
	inv.deps = app.ReadDeps{
		FS:      fsys.ReadOnly(),
		Git:     real.NewReadExec(real.NewExec(env.execEnv()), app.GitObservations()),
		Store:   state.New(root, fsys, lock, real.NewClock()),
		Version: buildInfo().Version,
	}
	if inv.dir != "" {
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
