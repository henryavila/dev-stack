package app

import (
	"context"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/plan"
	"github.com/henryavila/dev-stack/internal/resolve"
)

// CheckInput diz qual projeto olhar. Dir já vem resolvido pelo cmd; Profile ""
// é a base.
type CheckInput struct{ Dir, Profile string }

// Check compara um projeto com o host, um item por recurso, sem mudar nada:
// não recebe Applier (ADR 0003, item 5) nem lê o estado.
func Check(ctx context.Context, d ReadDeps, in CheckInput, emit func(domain.Event)) {
	p, ok := loadProject(d, in, emit)
	if !ok {
		return
	}
	want, conflicts := resolve.Merge(p.Requirements)
	emitConflicts(conflicts, emit)
	// Lista de itens vazia sairia 2.
	if len(want)+len(conflicts) == 0 {
		emitItem(emit, domain.Item{
			ID: string(domain.CommandCheck), State: domain.ItemSkip, Detail: "o projeto não pede nenhum recurso",
		})
		return
	}
	for _, r := range plan.Order(want) {
		emitItem(emit, checkResource(ctx, d, r))
	}
}

func checkResource(ctx context.Context, d ReadDeps, r domain.Resource) domain.Item {
	it := domain.Item{ID: r.Ref().String(), State: domain.ItemOK}
	got, err := observe(ctx, d, r)
	if err != nil {
		it.State, it.Detail = domain.ItemUnverified, err.Error()
		return it
	}
	if _, needed := plan.For(r, got); needed {
		it.State, it.Detail = domain.ItemFail, difference(r, got)
	}
	return it
}
