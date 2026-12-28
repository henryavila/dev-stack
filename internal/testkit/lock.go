package testkit

import (
	"context"
	"io/fs"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Lock é o fake de host.Lock, em memória.
type Lock struct {
	held *lease
}

var _ host.Lock = (*Lock)(nil)

func NewLock() *Lock {
	return &Lock{}
}

// TryAcquire não espera: ocupada, devolve *host.BusyError com o dono.
func (l *Lock) TryAcquire(ctx context.Context, holder domain.Command) (host.Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if l.held != nil {
		return nil, &host.BusyError{Holder: l.held.holder}
	}
	l.held = &lease{lock: l, holder: holder}
	return l.held, nil
}

type lease struct {
	lock   *Lock
	holder domain.Command
}

// Release solta a trava. A segunda chamada é fs.ErrClosed.
// escolha do executor: os ADRs não dizem o que o segundo Release devolve.
func (s *lease) Release() error {
	if s.lock.held != s {
		return fs.ErrClosed
	}
	s.lock.held = nil
	return nil
}
