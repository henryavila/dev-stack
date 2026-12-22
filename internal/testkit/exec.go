package testkit

import (
	"context"
	"fmt"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

type readExec struct {
	decl []domain.Observation
}

func (r readExec) Observe(_ context.Context, c host.Call) (host.Result, error) {
	if c.Limit <= 0 {
		return host.Result{}, fmt.Errorf("%w", host.ErrNoLimit)
	}
	limit, ok := domain.Match(r.decl, c.Argv)
	if !ok {
		return host.Result{}, host.ErrUndeclared
	}
	if c.Limit > limit {
		return host.Result{}, host.ErrOverLimit
	}
	return host.Result{}, fmt.Errorf("testkit: nenhum comando tem resposta no D06: %q", c.Argv[0])
}

type refuseExec struct{}

func (refuseExec) Run(_ context.Context, _ host.Call) (host.Result, error) {
	return host.Result{}, fmt.Errorf("testkit: Exec sem respostas no D06")
}
