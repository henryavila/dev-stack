//go:build !unix

package real

import (
	"context"
	"errors"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

type noLock struct{}

// NewLock devolve uma trava que nunca se deixa tomar: sem flock, dois comandos
// mudariam o host ao mesmo tempo.
func NewLock(string) host.Lock {
	return noLock{}
}

func (noLock) TryAcquire(context.Context, domain.Command) (host.Lease, error) {
	return nil, errors.New("a trava não é suportada neste sistema")
}
