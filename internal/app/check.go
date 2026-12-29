package app

import (
	"context"
	"fmt"

	"github.com/henryavila/dev-stack/internal/config"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/plan"
	"github.com/henryavila/dev-stack/internal/resolve"
)

// prodProfile é o perfil em que o devstack.lock é exigido (D05-54).
const prodProfile = "prod"

// CheckInput diz qual projeto olhar. Dir já vem resolvido pelo cmd; Profile ""
// é a base.
type CheckInput struct{ Dir, Profile string }

// Check compara um projeto com o host, um item por recurso, e em prod o
// binário com o devstack.lock, sem mudar nada: não recebe Applier (ADR 0003, item 5) nem lê o estado.
func Check(ctx context.Context, d ReadDeps, in CheckInput, emit func(domain.Event)) {
	p, ok := loadProject(d, in, emit)
	// Projeto lido e fora da faixa de project.devstack: o item do lock sai assim
	// mesmo, porque é ele que diz qual binário rodar.
	if in.Profile == prodProfile && p.ID != "" {
		emitItem(emit, lockItem(p.Lock, d.Version))
	}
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

// lockItem compara o binário com a versão do lock, exata.
func lockItem(lock config.Lock, version string) domain.Item {
	it := domain.Item{ID: "devstack/version", State: domain.ItemFail}
	release := "rode o binário que o preflight/fetch.sh --project <pasta> entrega"
	switch {
	case lock.Version == "":
		it.Detail = fmt.Sprintf("em prod vale a versão exata do %s, e o projeto não tem um; o devstack é %q",
			config.Files()[len(config.Files())-1], version)
		it.Hint = "grave o lock com a versão e os SHA-256 da release (ADR 0030, item 3) e faça o commit"
	// escolha do executor: sem versão é o build que não a traz; pseudo-versão e
	// +dirty são uma versão, e não a do lock.
	case version == "" || version == "(devel)":
		it.State, it.Hint = domain.ItemUnverified, release
		it.Detail = fmt.Sprintf("o lock pede %s e o binário não traz a versão (%q)", lock.Version, version)
	case version != lock.Version:
		it.Hint = release
		it.Detail = fmt.Sprintf("o lock pede %s e o devstack é %s", lock.Version, version)
	default:
		it.State, it.Label = domain.ItemOK, "devstack "+version+", a do lock"
	}
	return it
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
		return it
	}
	return noted(it, got)
}

// noted é o item do recurso que está como o pedido: o aviso do provider, se há
// um, o faz warn (ADR 0031, item 5).
func noted(it domain.Item, got domain.State) domain.Item {
	if note := got.Spec[domain.SpecNote]; note != "" {
		it.State, it.Detail = domain.ItemWarn, note
	}
	return it
}
