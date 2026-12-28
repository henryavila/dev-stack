// Package ca é o provider do tipo ca: a autoridade certificadora local, que
// assina os certificados dos sites .test, e a confiança do host nela (ADR 0001;
// ADR 0028, item 3).
//
// A chave privada só existe em memória como *ecdsa.PrivateKey e no arquivo
// 0600: não entra em erro, em Spec nem em argumento de programa.
package ca

import (
	"context"
	"crypto/x509"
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
// deve, nenhuma troca parou no meio e o host confia nele. O resto é "não
// existe", e o create decide se aproveita a chave.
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
	if !s.usable(now) || !s.tidy || s.past != nil {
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
// confiança, ou está com o modo errado, fica com a mesma chave.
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
		s = store{pair: fresh, past: s.outgoing()}
	} else if s.past != nil && s.past.unknown {
		// A anterior não tem nome: só com a nova fora o TrustCA a procura.
		if err := a.rw.Platform.UntrustCA(ctx, encode(pemCert, s.cert.Raw)); err != nil {
			return err
		}
	}
	if err := sweep(a.rw.FS, a.rw.Data); err != nil {
		return err
	}
	if !s.tidy {
		if err := s.save(a.rw.FS, a.rw.Data); err != nil {
			return err
		}
	}
	return a.trust(ctx, s)
}

// trust põe a CA nova e, numa troca, tira as anteriores antes de esquecê-las. O
// primeiro TrustCA já costuma tirá-las, no mesmo pedido de administrador, e o
// resto só olha.
//
// O Windows pode ter a nova e a velha juntas: a elevação morreu no meio, ou a
// pessoa importou a nova. Ali o TrustCA não tiraria nada, e gastaria com a tarefa
// velha o único pedido do comando; por isso ele só vem antes quando falta a nova.
// O UntrustCA pode levar a nova junto, e o TrustCA do fim a repõe.
func (a applier) trust(ctx context.Context, s store) error {
	fresh := encode(pemCert, s.cert.Raw)
	if s.past == nil {
		return a.rw.Platform.TrustCA(ctx, fresh)
	}
	there, err := a.rw.Platform.CATrusted(ctx, fresh)
	if err == nil && !there {
		err = a.rw.Platform.TrustCA(ctx, fresh)
	}
	if err != nil {
		return err
	}
	for _, old := range s.past.certs {
		// O relógio que voltou faz a CA que ia sair servir de novo.
		if old.Equal(s.cert) {
			continue
		}
		if err := a.rw.Platform.UntrustCA(ctx, encode(pemCert, old.Raw)); err != nil {
			return err
		}
	}
	if err := a.rw.Platform.TrustCA(ctx, fresh); err != nil {
		return err
	}
	return removeMaybe(a.rw.FS, pastPath(a.rw.Data))
}

// remove tira a confiança antes de apagar, e o certificado sai por último: ele
// é quem diz, a uma remoção que parou no meio, em que CA o host confia. Depois de
// uma troca que parou no meio, pode ser na anterior.
func (a applier) remove(ctx context.Context) error {
	s, err := load(a.rw.FS, a.rw.Data)
	if err != nil {
		return err
	}
	const redo = "rode devstack install, que a refaz, e repita a remoção"
	var trusted []*x509.Certificate
	switch {
	case s.cert == nil && (s.hasCert || s.hasKey || s.past != nil):
		return errors.New("o certificado da CA local falta ou não se lê, e sem ele não dá para tirar a confiança do sistema: " + redo)
	case s.past != nil && s.past.unknown:
		return errors.New("a criação da CA local parou no meio, e o sistema pode ainda confiar numa anterior, que não está mais no disco: " + redo)
	case s.past != nil:
		trusted = s.past.certs
	}
	if s.cert != nil {
		trusted = append(trusted, s.cert)
	}
	for _, cert := range trusted {
		if err := a.rw.Platform.UntrustCA(ctx, encode(pemCert, cert.Raw)); err != nil {
			return err
		}
	}
	return erase(a.rw.FS, a.rw.Data)
}
