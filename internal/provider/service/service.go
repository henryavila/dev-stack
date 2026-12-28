// Package service é o provider do tipo service: um serviço do sistema, pela
// plataforma (ADR 0001; ADR 0028, item 3).
package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

const (
	attrVersion = "version" // no pedido, a versão exata; no observado fora dela, a real
	runStarted  = "started" // o único run que o provider sabe conferir
)

// Describe não declara comando: só fala com a Platform.
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindService, Removal: domain.RemovalTested}
}

type observer struct{ ro host.ReadPorts }

// NewObserver observa pela porta de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer { return observer{ro} }

// Observe responde nos termos do pedido (ADR 0026, item 5): a versão que serve
// devolve o min, o below e o version pedidos; a que não serve, só a version
// real. O run volta quando o serviço está habilitado e de pé.
func (o observer) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	want, err := parseAsk(r)
	if err != nil {
		return domain.State{}, err
	}
	st, err := o.ro.Platform.Service(ctx, r.ID)
	if err != nil || !st.Installed {
		return domain.State{}, err
	}
	fits, err := want.fits(st.Version)
	if err != nil {
		return domain.State{}, err
	}
	spec := map[string]string{}
	if fits {
		copyKeys(spec, r.Spec, domain.SpecMin, domain.SpecBelow, attrVersion)
	} else {
		spec[attrVersion] = st.Version
	}
	if st.Enabled && st.Active {
		copyKeys(spec, r.Spec, domain.SpecRun)
	}
	return domain.State{Exists: true, Spec: spec}, nil
}

// copyKeys copia de from as chaves pedidas, já conferidas.
func copyKeys(to, from map[string]string, keys ...string) {
	for _, k := range keys {
		if v, ok := from[k]; ok {
			to[k] = v
		}
	}
}

// ask é o pedido lido: a faixa e, se houver, a versão exata.
type ask struct {
	ref   domain.Ref
	span  domain.Range
	exact string
}

// parseAsk recusa o atributo que o provider não sabe conferir.
func parseAsk(r domain.Resource) (ask, error) {
	for _, k := range slices.Sorted(maps.Keys(r.Spec)) {
		switch k {
		case domain.SpecMin, domain.SpecBelow, attrVersion:
		case domain.SpecRun:
			if r.Spec[k] != runStarted {
				return ask{}, fmt.Errorf("%s: %s=%q não é suportado; só %q", r.Ref(), k, r.Spec[k], runStarted)
			}
		default:
			return ask{}, fmt.Errorf("%s: o provider service não conhece o atributo %q", r.Ref(), k)
		}
	}
	span, err := domain.NewRange(r.Spec[domain.SpecMin], r.Spec[domain.SpecBelow])
	if err != nil {
		return ask{}, fmt.Errorf("%s: %w", r.Ref(), err)
	}
	out := ask{ref: r.Ref(), span: span}
	if v, ok := r.Spec[attrVersion]; ok {
		if _, err := domain.ParseVersion(v); err != nil {
			return ask{}, fmt.Errorf("%s: %s: %w", r.Ref(), attrVersion, err)
		}
		out.exact = v
	}
	return out, nil
}

// fits diz se a versão serve ao pedido.
func (a ask) fits(version string) (bool, error) {
	v, err := domain.ParseVersion(version)
	if err != nil {
		return false, fmt.Errorf("%s: %w", a.ref, err)
	}
	if a.exact == "" {
		return a.span.Contains(v), nil
	}
	exact, err := domain.ParseVersion(a.exact)
	return err == nil && a.span.Contains(v) && v.Compare(exact) == 0, err
}

// String é o pedido de versão, para a mensagem de recusa.
func (a ask) String() string {
	if a.exact == "" {
		return a.span.String()
	}
	return strings.TrimSpace(a.span.String() + " =" + a.exact)
}

type applier struct{ rw host.Ports }

// NewApplier aplica pela porta completa.
func NewApplier(rw host.Ports) provider.Applier { return applier{rw} }

// Apply instala, sobe ou para. A remoção não desinstala.
func (a applier) Apply(ctx context.Context, act domain.Action) error {
	r := act.Resource
	want, err := parseAsk(r)
	if err != nil {
		return err
	}
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate:
		return a.create(ctx, r.ID, want)
	case domain.EffectStart:
		return a.rw.Platform.StartService(ctx, r.ID)
	case domain.EffectRewrite:
		return a.refuseRewrite(ctx, r.ID, want)
	case domain.EffectDestructive:
		return a.rw.Platform.RemoveService(ctx, r.ID)
	default:
		return fmt.Errorf("o provider service não aplica o efeito %q", act.Effect)
	}
}

// create confere a versão que ficaria no host antes de instalar. A candidata sai
// das listas de pacotes, que podem estar vazias ou velhas: elas são atualizadas
// antes da comparação (ADR 0028, item 1), senão o apt instalaria outra versão.
func (a applier) create(ctx context.Context, id string, want ask) error {
	st, err := a.rw.Platform.Service(ctx, id)
	if err != nil {
		return err
	}
	version, what := st.Version, "instalada"
	if !st.Installed {
		if err := a.rw.Platform.RefreshPackages(ctx); err != nil {
			return err
		}
		if st, err = a.rw.Platform.Service(ctx, id); err != nil {
			return err
		}
		if version, what = st.Candidate, "que seria instalada"; version == "" {
			return fmt.Errorf("%s: o repositório do sistema não tem o pacote deste serviço; nada foi instalado: "+
				"confira os repositórios do sistema", want.ref)
		}
	}
	fits, err := want.fits(version)
	if err != nil {
		return fmt.Errorf("a versão %s não se lê; nada foi instalado: %w", what, err)
	}
	if !fits {
		return fmt.Errorf("%s: a versão %s é %s e o pedido é %s; nada foi instalado: ajuste a faixa no devstack.toml",
			want.ref, what, version, want)
	}
	return a.rw.Platform.InstallService(ctx, id)
}

// refuseRewrite é sempre erro: o rewrite de um serviço seria trocar de versão.
func (a applier) refuseRewrite(ctx context.Context, id string, want ask) error {
	st, err := a.rw.Platform.Service(ctx, id)
	if err != nil {
		return err
	}
	return fmt.Errorf("a versão instalada (%s) está fora da faixa; o devstack não migra versão "+
		"(pedido: %s %s): ajuste a faixa no devstack.toml ou migre à mão", st.Version, want.ref, want)
}
