package main

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
)

// windowsExec é o ReadExec do adaptador wsl (ADR 0029, item 6). A chamada traz o
// caminho absoluto do programa, e a declaração só tem o nome: a pasta do caminho
// vira o PATH inteiro dela, e o da pessoa não conta. O programa roda sem nenhuma
// outra variável.
//
// Uma chamada custa perto de um segundo, e cada recurso que olha o Windows faz a
// mesma: a resposta, ou o erro, vale até um Applier rodar um comando.
type windowsExec struct {
	decl []domain.Observation

	mu   sync.Mutex
	seen map[string]windowsAnswer // pelo argv
}

type windowsAnswer struct {
	res host.Result
	err error
}

var _ host.ReadExec = (*windowsExec)(nil)

func newWindowsExec(decl []domain.Observation) *windowsExec {
	return &windowsExec{decl: decl, seen: map[string]windowsAnswer{}}
}

func (w *windowsExec) Observe(ctx context.Context, c host.Call) (host.Result, error) {
	if len(c.Argv) == 0 || !filepath.IsAbs(c.Argv[0]) {
		return host.Result{}, host.ErrUndeclared
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	key := strings.Join(c.Argv, "\x00")
	if got, ok := w.seen[key]; ok {
		return got.res, got.err
	}
	dir, name := filepath.Split(c.Argv[0])
	c.Argv = append([]string{name}, c.Argv[1:]...)
	res, err := real.NewReadExec(real.NewExec([]string{"PATH=" + dir}), w.decl).Observe(ctx, c)
	if ctx.Err() == nil {
		w.seen[key] = windowsAnswer{res, err}
	}
	return res, err
}

func (w *windowsExec) forget() {
	w.mu.Lock()
	defer w.mu.Unlock()
	clear(w.seen)
}

// forgetful é o Exec dos Appliers no WSL.
type forgetful struct {
	host.Exec
	windows *windowsExec
}

func (f forgetful) Run(ctx context.Context, c host.Call) (host.Result, error) {
	defer f.windows.forget()
	return f.Exec.Run(ctx, c)
}
