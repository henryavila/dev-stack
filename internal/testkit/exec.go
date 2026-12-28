package testkit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Step é uma chamada esperada e a resposta dela.
type Step struct {
	Call   host.Call // compara Argv, Dir, Root e TTY; Limit só tem de ser > 0
	Result host.Result
	Err    error
}

// Exec é o fake de host.Exec: um roteiro, em ordem. É seguro para uso
// concorrente.
type Exec struct {
	mu      sync.Mutex
	steps   []Step
	refused []string // argv de toda chamada recusada, para o harness
}

var _ host.Exec = (*Exec)(nil)

func NewExec(steps []Step) *Exec {
	return &Exec{steps: slices.Clone(steps)}
}

// Run responde com o próximo passo do roteiro. A chamada fora dele é erro e
// não consome o passo.
func (e *Exec) Run(ctx context.Context, c host.Call) (host.Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.refusal(ctx, c); err != nil {
		e.refused = append(e.refused, strings.Join(c.Argv, " "))
		return host.Result{}, err
	}
	step := e.steps[0]
	e.steps = e.steps[1:]
	// Em root, 124 é o timeout encerrando o comando no limite, e 125, 126 e 127
	// são ele dizendo que o comando não rodou.
	if code := step.Result.Code; step.Err == nil && c.Root {
		switch {
		case code == 124:
			return host.Result{}, host.ErrLimit
		case code >= 125 && code <= 127:
			return step.Result, fmt.Errorf("testkit: o comando de root não rodou: código %d", code)
		}
	}
	return step.Result, step.Err
}

// refusal diz por que a chamada não roda; nil é que ela é o próximo passo.
func (e *Exec) refusal(ctx context.Context, c host.Call) error {
	if c.Limit <= 0 {
		return host.ErrNoLimit
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// O nome que o real recusa antes de procurar o programa (ADR 0026, item 3).
	if len(c.Argv) > 0 && (strings.HasPrefix(c.Argv[0], "-") || c.Root && strings.Contains(c.Argv[0], "=")) {
		return fmt.Errorf("testkit: programa %q: o nome seria lido como opção ou variável", c.Argv[0])
	}
	if c.Root && len(c.Env) > 0 {
		return errors.New("testkit: chamada de root com Env: o sudo descartaria as variáveis")
	}
	if c.TTY && (c.Root || c.Stdin != nil) {
		return errors.New("testkit: chamada com TTY não leva Root nem Stdin")
	}
	if len(e.steps) == 0 || !sameCall(e.steps[0].Call, c) {
		return fmt.Errorf("testkit: chamada fora do roteiro: %q (dir %q, root %v)",
			strings.Join(c.Argv, " "), c.Dir, c.Root)
	}
	return nil
}

func sameCall(want, got host.Call) bool {
	return slices.Equal(want.Argv, got.Argv) && want.Dir == got.Dir && want.Root == got.Root && want.TTY == got.TTY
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

func (r readExec) Observe(ctx context.Context, c host.Call) (host.Result, error) {
	if err := r.check(c); err != nil {
		r.exec.mu.Lock()
		defer r.exec.mu.Unlock()
		r.exec.refused = append(r.exec.refused, strings.Join(c.Argv, " "))
		return host.Result{}, err
	}
	return r.exec.Run(ctx, c)
}

// check recusa antes de olhar o roteiro, na ordem: sem limite, root, não
// declarado e acima do declarado.
// escolha do executor: os ADRs não dizem a ordem entre as recusas.
func (r readExec) check(c host.Call) error {
	if c.Limit <= 0 {
		return host.ErrNoLimit
	}
	if c.Root {
		return host.ErrRootDenied
	}
	limit, ok := domain.Match(r.decl, c.Argv)
	if !ok {
		return host.ErrUndeclared
	}
	if c.Limit > limit {
		return host.ErrOverLimit
	}
	if c.TTY {
		return fmt.Errorf("%w: TTY", host.ErrUndeclared)
	}
	if slices.ContainsFunc(c.Env, func(kv string) bool { return strings.HasPrefix(kv, "PATH=") }) {
		return fmt.Errorf("%w: Env troca o PATH", host.ErrUndeclared)
	}
	return nil
}
