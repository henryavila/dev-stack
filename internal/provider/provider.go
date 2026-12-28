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

// VaultDiff é uma chave que difere entre duas versões de um item do cofre
// (ADR 0031, item 7). Nunca leva valor. Change é "nova", "mudou" ou "saiu".
type VaultDiff struct{ Item, Key, Change string }

// Vault são as operações do cofre que não são de um recurso só (ADR 0031, item
// 7). Os outros métodos do ADR entram com os verbos que os usam.
type Vault interface {
	// Refresh clona o repositório ou faz pull --ff-only. O erro diz o que há:
	// com fs.ErrNotExist, não há clone nenhum; com domain.ErrNeedsUser, o clone
	// e o remoto divergiram; com outro, vale o clone que já existe.
	Refresh(ctx context.Context, repo string) error
}
