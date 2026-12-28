// Package ca é o provider do tipo ca: a autoridade certificadora local, que
// assina os certificados dos sites .test, e a confiança do host nela (ADR 0001;
// ADR 0028, item 3).
//
// A chave privada só existe em memória como *ecdsa.PrivateKey e no arquivo
// 0600: não entra em erro, em Spec nem em argumento de programa.
package ca

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// localID é a única CA que existe.
const localID = "local"

// Describe não declara comando: só fala com o FS e a Platform.
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindCA, Removal: domain.RemovalTested}
}

// plain recusa outra CA e o pedido com atributo: o ca não sabe conferir nenhum.
func plain(r domain.Resource) error {
	if r.ID != localID {
		return fmt.Errorf("o provider ca só conhece a CA %q, e não %q", localID, r.ID)
	}
	if len(r.Spec) != 0 {
		return fmt.Errorf("%s: o provider ca não conhece o atributo %q", r.Ref(), slices.Sorted(maps.Keys(r.Spec))[0])
	}
	return nil
}

type observer struct{ ro host.ReadPorts }

// NewObserver observa pelas portas de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer { return observer{ro} }

// Observe diz que a CA existe quando o par do disco serve, está guardado como
// deve e o host confia nele. O resto é "não existe", e o create decide se
// aproveita a chave.
func (o observer) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	if err := plain(r); err != nil {
		return domain.State{}, err
	}
	s, err := load(o.ro.FS, o.ro.Data)
	if err != nil {
		return domain.State{}, err
	}
	now := o.ro.Clock.Now()
	if err := s.early(now); err != nil {
		return domain.State{}, err
	}
	if !s.usable(now) || !s.tidy {
		return domain.State{}, nil
	}
	trusted, err := o.ro.Platform.CATrusted(ctx, encode(pemCert, s.cert.Raw))
	return domain.State{Exists: trusted}, err
}

type applier struct{ rw host.Ports }

// NewApplier aplica pelas portas completas.
func NewApplier(rw host.Ports) provider.Applier { return applier{rw} }

// Apply cria ou tira a CA.
func (a applier) Apply(ctx context.Context, act domain.Action) error {
	if err := plain(act.Resource); err != nil {
		return err
	}
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate:
		return a.create(ctx)
	case domain.EffectDestructive:
		return a.remove(ctx)
	default:
		return fmt.Errorf("o provider ca não aplica o efeito %q", act.Effect)
	}
}

// create só gera outra CA quando a do disco não serve: a que só perdeu a
// confiança, ou está com o modo errado, fica com a mesma chave. A que vai ser
// trocada perde a confiança antes: depois da troca, ninguém saberia tirá-la.
func (a applier) create(ctx context.Context) error {
	s, err := load(a.rw.FS, a.rw.Data)
	if err != nil {
		return err
	}
	now := a.rw.Clock.Now()
	if err := s.early(now); err != nil {
		return err
	}
	if !s.usable(now) {
		limits, err := nameLimits()
		if err != nil {
			return err
		}
		fresh, err := generate(now, limits)
		if err != nil {
			return fmt.Errorf("gerar a CA local: %w", err)
		}
		if s.cert != nil {
			if err := a.rw.Platform.UntrustCA(ctx, encode(pemCert, s.cert.Raw)); err != nil {
				return err
			}
		}
		s = store{pair: fresh}
	}
	if err := sweep(a.rw.FS, a.rw.Data); err != nil {
		return err
	}
	if !s.tidy {
		if err := s.save(a.rw.FS, a.rw.Data); err != nil {
			return err
		}
	}
	return a.rw.Platform.TrustCA(ctx, encode(pemCert, s.cert.Raw))
}

// remove tira a confiança antes de apagar, e o certificado sai por último: ele
// é quem diz, a uma remoção que parou no meio, em que CA o host confia.
func (a applier) remove(ctx context.Context) error {
	s, err := load(a.rw.FS, a.rw.Data)
	if err != nil {
		return err
	}
	if s.cert != nil {
		if err := a.rw.Platform.UntrustCA(ctx, encode(pemCert, s.cert.Raw)); err != nil {
			return err
		}
	} else if s.hasCert || s.hasKey {
		return errors.New("o certificado da CA local falta ou não se lê, e sem ele não dá para tirar a confiança do sistema: " +
			"rode devstack install, que o refaz, e repita a remoção")
	}
	return erase(a.rw.FS, a.rw.Data)
}
