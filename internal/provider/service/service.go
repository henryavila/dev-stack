// Package service é o provider do tipo service: um serviço do sistema, pela
// plataforma (ADR 0001; ADR 0028, item 3).
package service

import (
	"context"
	"fmt"
	"maps"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// attrVersion é a chave com a versão real, que só o observado traz.
const attrVersion = "version"

// Describe não declara comando: só fala com a Platform.
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindService, Removal: domain.RemovalTested}
}

type observer struct{ ro host.ReadPorts }

// NewObserver observa pela porta de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer { return observer{ro} }

// Observe responde nos termos do pedido (ADR 0026, item 5): na faixa, o min e
// o below pedidos; fora, só a versão real. O run volta quando o serviço está
// habilitado e de pé.
func (o observer) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	st, err := o.ro.Platform.Service(ctx, r.ID)
	if err != nil || !st.Installed {
		return domain.State{}, err
	}
	_, fits, err := inRange(r, st.Version)
	if err != nil {
		return domain.State{}, err
	}
	spec := maps.Clone(r.Spec)
	if !fits {
		delete(spec, domain.SpecMin)
		delete(spec, domain.SpecBelow)
		spec[attrVersion] = st.Version // fora da faixa há min ou below: spec existe
	}
	if !st.Enabled || !st.Active {
		delete(spec, domain.SpecRun)
	}
	return domain.State{Exists: true, Spec: spec}, nil
}

// inRange diz se a versão cabe na faixa do pedido, e qual é a faixa.
func inRange(r domain.Resource, version string) (domain.Range, bool, error) {
	span, err := domain.NewRange(r.Spec[domain.SpecMin], r.Spec[domain.SpecBelow])
	if err != nil {
		return span, false, fmt.Errorf("%s: %w", r.Ref(), err)
	}
	v, err := domain.ParseVersion(version)
	if err != nil {
		return span, false, fmt.Errorf("%s: %w", r.Ref(), err)
	}
	return span, span.Contains(v), nil
}

type applier struct{ rw host.Ports }

// NewApplier aplica pela porta completa.
func NewApplier(rw host.Ports) provider.Applier { return applier{rw} }

// Apply instala, sobe ou para. A remoção não desinstala.
func (a applier) Apply(ctx context.Context, act domain.Action) error {
	r := act.Resource
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate:
		return a.create(ctx, r)
	case domain.EffectStart:
		return a.rw.Platform.StartService(ctx, r.ID)
	case domain.EffectRewrite:
		return a.refuseRewrite(ctx, r)
	case domain.EffectDestructive:
		return a.rw.Platform.RemoveService(ctx, r.ID)
	default:
		return fmt.Errorf("o provider service não aplica o efeito %q", act.Effect)
	}
}

// create confere a versão que ficaria no host antes de instalar.
func (a applier) create(ctx context.Context, r domain.Resource) error {
	st, err := a.rw.Platform.Service(ctx, r.ID)
	if err != nil {
		return err
	}
	version, what := st.Candidate, "que seria instalada"
	if st.Installed {
		version, what = st.Version, "instalada"
	}
	span, fits, err := inRange(r, version)
	if err != nil {
		return fmt.Errorf("a versão %s não se lê; nada foi instalado: %w", what, err)
	}
	if !fits {
		return fmt.Errorf("%s: a versão %s é %s e o pedido é %s; nada foi instalado: ajuste a faixa no devstack.toml",
			r.Ref(), what, version, span)
	}
	return a.rw.Platform.InstallService(ctx, r.ID)
}

// refuseRewrite é sempre erro: o rewrite de um serviço seria trocar de versão.
func (a applier) refuseRewrite(ctx context.Context, r domain.Resource) error {
	st, err := a.rw.Platform.Service(ctx, r.ID)
	if err != nil {
		return err
	}
	span, err := domain.NewRange(r.Spec[domain.SpecMin], r.Spec[domain.SpecBelow])
	if err != nil {
		return fmt.Errorf("%s: %w", r.Ref(), err)
	}
	return fmt.Errorf("a versão instalada (%s) está fora da faixa; o devstack não migra versão "+
		"(pedido: %s %s): ajuste a faixa no devstack.toml ou migre à mão", st.Version, r.Ref(), span)
}
