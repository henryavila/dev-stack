// Package provider guarda a interface de um provider de recurso: o que ele
// descreve sem portas, o que observa e o que aplica (ADR 0001; ADR 0023).
// Recebe as portas do host pelos construtores de cada provider (ADR 0002).
package provider

import (
	"context"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Descriptor é o que se sabe de um provider sem portas.
type Descriptor struct {
	Kind         domain.ResourceKind  // ADR 0001
	Removal      domain.Removal       // ADR 0010, regra 6
	Observations []domain.Observation // D05-36
}

// Observer observa um tipo de recurso. É tudo o que check e prod recebem
// (ADR 0003, itens 5 e 6): sem Apply, o ReadOnlyExecutor não aplica por tipo.
type Observer interface {
	Observe(ctx context.Context, r domain.Resource) (domain.State, error)
}

// Applier aplica ações a um tipo de recurso. Só o executor o chama (ADR 0003, item 2).
type Applier interface {
	Apply(ctx context.Context, a domain.Action) error
}
