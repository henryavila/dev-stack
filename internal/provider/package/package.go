// Package pkg é o provider do tipo package: um pacote do sistema, pela
// plataforma (ADR 0001; ADR 0028, item 3). A pasta se chama package, que é
// palavra reservada.
package pkg

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// Describe não declara comando: só fala com a Platform. Não remove, porque o
// pacote pode ser de outro (ADR 0008).
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindPackage, Removal: domain.RemovalNever}
}

type observer struct{ ro host.ReadPorts }

// NewObserver observa pela porta de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer { return observer{ro} }

// plain recusa o pedido com atributo: o package não sabe conferir nenhum.
func plain(r domain.Resource) error {
	if len(r.Spec) == 0 {
		return nil
	}
	return fmt.Errorf("%s: o provider package não conhece o atributo %q",
		r.Ref(), slices.Sorted(maps.Keys(r.Spec))[0])
}

// Observe não tem atributo a devolver: o pacote está instalado ou não.
func (o observer) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	if err := plain(r); err != nil {
		return domain.State{}, err
	}
	st, err := o.ro.Platform.Package(ctx, r.ID)
	if err != nil {
		return domain.State{}, err
	}
	return domain.State{Exists: st.Installed}, nil
}

type applier struct{ rw host.Ports }

// NewApplier aplica pela porta completa.
func NewApplier(rw host.Ports) provider.Applier { return applier{rw} }

// Apply instala; o nome que o repositório não tem é a plataforma que recusa.
func (a applier) Apply(ctx context.Context, act domain.Action) error {
	if err := plain(act.Resource); err != nil {
		return err
	}
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate:
		return a.rw.Platform.InstallPackage(ctx, act.Resource.ID)
	default:
		return fmt.Errorf("o provider package não aplica o efeito %q", act.Effect)
	}
}
