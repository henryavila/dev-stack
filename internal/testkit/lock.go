package testkit

import (
	"context"
	"io/fs"
	"sync"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Lock é o fake de host.Lock, em memória, seguro para uso concorrente.
type Lock struct {
	mu   sync.Mutex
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
	l.mu.Lock()
	defer l.mu.Unlock()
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
	s.lock.mu.Lock()
	defer s.lock.mu.Unlock()
	if s.lock.held != s {
		return fs.ErrClosed
	}
	s.lock.held = nil
	return nil
}
