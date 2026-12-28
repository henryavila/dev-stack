package host

import (
	"context"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Lock é a trava das operações que mudam o host (ADR 0010). TryAcquire não
// espera: ocupada, devolve *BusyError com o comando dono.
type Lock interface {
	TryAcquire(ctx context.Context, holder domain.Command) (Lease, error)
}

// Lease é a trava tomada; Release a solta.
type Lease interface {
	Release() error
}

// BusyError diz que outra operação tem a trava.
type BusyError struct {
	Holder domain.Command
}

func (e *BusyError) Error() string {
	var unknown domain.Command
	if e.Holder == unknown {
		return "trava ocupada: dono desconhecido"
	}
	return "trava ocupada pelo comando " + string(e.Holder)
}
