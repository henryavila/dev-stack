package testkit

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Step é uma chamada esperada e a resposta dela.
type Step struct {
	Call   host.Call // compara Argv, Dir e Root; Limit só tem de ser > 0
	Result host.Result
	Err    error
}

// Exec é o fake de host.Exec: um roteiro, em ordem. É seguro para uso
// concorrente.
type Exec struct {
	mu    sync.Mutex
	steps []Step
}

var _ host.Exec = (*Exec)(nil)

func NewExec(steps []Step) *Exec {
	return &Exec{steps: slices.Clone(steps)}
}

// Run responde com o próximo passo do roteiro. A chamada fora dele é erro e
// não consome o passo.
func (e *Exec) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if c.Limit <= 0 {
		return host.Result{}, host.ErrNoLimit
	}
	if err := ctx.Err(); err != nil {
		return host.Result{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.steps) == 0 || !sameCall(e.steps[0].Call, c) {
		return host.Result{}, fmt.Errorf("testkit: chamada fora do roteiro: %q (dir %q, root %v)",
			strings.Join(c.Argv, " "), c.Dir, c.Root)
	}
	step := e.steps[0]
	e.steps = e.steps[1:]
	return step.Result, step.Err
}

func sameCall(want, got host.Call) bool {
	return slices.Equal(want.Argv, got.Argv) && want.Dir == got.Dir && want.Root == got.Root
}

// Read devolve a porta de leitura sobre o mesmo roteiro, presa à declaração.
func (e *Exec) Read(decl []domain.Observation) host.ReadExec {
	return readExec{exec: e, decl: slices.Clone(decl)}
}

// Rest devolve os passos que não foram chamados.
func (e *Exec) Rest() []Step {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.steps)
}

type readExec struct {
	exec *Exec
	decl []domain.Observation
}

// Observe recusa antes de olhar o roteiro, na ordem: sem limite, root, não
// declarado e acima do declarado.
// escolha do executor: os ADRs não dizem a ordem entre as recusas.
func (r readExec) Observe(ctx context.Context, c host.Call) (host.Result, error) {
	if c.Limit <= 0 {
		return host.Result{}, host.ErrNoLimit
	}
	if c.Root {
		return host.Result{}, host.ErrRootDenied
	}
	limit, ok := domain.Match(r.decl, c.Argv)
	if !ok {
		return host.Result{}, host.ErrUndeclared
	}
	if c.Limit > limit {
		return host.Result{}, host.ErrOverLimit
	}
	return r.exec.Run(ctx, c)
}
