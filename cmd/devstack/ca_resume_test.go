package main

import (
	"context"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// linuxSpy anota em changed cada vez que a confiança do Linux muda.
type linuxSpy struct {
	host.Platform
	changed *[]string
}

func (l linuxSpy) note(ctx context.Context, what string, cert []byte, do func() error) error {
	before, errBefore := l.CATrusted(ctx, cert)
	err := do()
	after, errAfter := l.CATrusted(ctx, cert)
	if before != after {
		*l.changed = append(*l.changed, what)
	}
	return errors.Join(err, errBefore, errAfter)
}

func (l linuxSpy) TrustCA(ctx context.Context, cert []byte) error {
	return l.note(ctx, "confia", cert, func() error { return l.Platform.TrustCA(ctx, cert) })
}

func (l linuxSpy) UntrustCA(ctx context.Context, cert []byte) error {
	return l.note(ctx, "tira", cert, func() error { return l.Platform.UntrustCA(ctx, cert) })
}

func (h *swapHost) loseKey() { h.t.Helper(); h.ok(h.fs.Remove(swapKey)) }

// staleSync deixa no Windows o sync.ps1 de outra versão.
func (h *swapHost) staleSync() {
	h.t.Helper()
	h.ok(h.fs.WriteFile(windowsState+"/sync", []byte("velho"), 0o600))
}

// importByHand põe no Windows a CA do disco como a pessoa poria: fora da lista
// das que o devstack pôs.
func (h *swapHost) importByHand() {
	h.t.Helper()
	block, _ := pem.Decode(h.read(swapCert))
	h.ok(h.fs.WriteFile(fmt.Sprintf("%s/%X%s", windowsCA, sha256.Sum256(block.Bytes), foreignCA), nil, 0o600))
}

// acceptLate é a pessoa que aceita o pedido depois que o comando desistiu.
func (h *swapHost) acceptLate() {
	h.t.Helper()
	_, err := diskWindowsWriter{h.fs}.Run(context.Background(), h.pending)
	h.ok(err)
}

type resumeCase struct {
	name    string
	first   bool // não havia CA nenhuma
	spoil   func(*swapHost)
	fates   []string // a sorte de cada install que parou
	between func(*swapHost)
	// os pedidos de cada install seguinte, até o que termina
	asks [][]string
	// o que muda no Linux depois do primeiro install
	linux []string
	by    bool // a CA nova está lá pela mão da pessoa
}

// resumeCases: sem spoil, a CA perde a chave.
func resumeCases() []resumeCase {
	install, untrust, none := []string{"install"}, []string{"untrust"}, []string(nil)
	thrice := []string{refuses, refuses, refuses}
	stale := func(h *swapHost) { h.loseKey(); h.staleSync() }
	noCert := func(h *swapHost) { h.t.Helper(); h.ok(h.fs.Remove(swapCert)) }
	return []resumeCase{
		{name: "primeira, aceita depois do prazo", first: true, fates: []string{tooSlow}, between: (*swapHost).acceptLate, asks: [][]string{none}},
		{name: "primeira, recusada três vezes", first: true, fates: thrice, asks: [][]string{install}},
		{name: "troca aceita depois do prazo", fates: []string{tooSlow}, between: (*swapHost).acceptLate, asks: [][]string{none}},
		{name: "troca recusada", fates: []string{refuses}, asks: [][]string{install}},
		{name: "troca recusada três vezes", fates: thrice, asks: [][]string{install}},
		{name: "troca recusada, sync velho", spoil: stale, fates: []string{refuses}, asks: [][]string{install}},
		{name: "nova importada à mão", fates: []string{refuses}, between: (*swapHost).importByHand, asks: [][]string{untrust}, by: true},
		{name: "morta no meio", fates: []string{diesMid}, asks: [][]string{untrust, install}},
		{name: "morta no meio, sync velho", spoil: stale, fates: []string{diesMid}, asks: [][]string{untrust, install}},
		{name: "desconhecida, morta no meio, sync velho", spoil: func(h *swapHost) { noCert(h); h.staleSync() },
			fates: []string{diesMid}, asks: [][]string{untrust, install}, linux: []string{"tira", "confia", "tira", "confia"}},
		{name: "desconhecida, aceita depois do prazo", spoil: noCert, fates: []string{tooSlow}, between: (*swapHost).acceptLate,
			asks: [][]string{untrust, install}, linux: []string{"tira", "confia", "tira", "confia"}},
	}
}

// Quantos pedidos de administrador custa terminar o que parou. Cada install que
// parou por recusa ou prazo também fez um pedido só.
func TestRetomadaDaCA(t *testing.T) {
	for _, c := range resumeCases() {
		t.Run(c.name, func(t *testing.T) {
			h := newSwapHost(t)
			if !c.first {
				h.ok(h.apply(domain.EffectCreate))
				if c.spoil == nil {
					c.spoil = (*swapHost).loseKey
				}
				c.spoil(h)
			}
			for i, fate := range c.fates {
				h.fate, h.asked = fate, nil
				if err := h.apply(domain.EffectCreate); err == nil || len(h.asked) != 1 {
					t.Fatalf("install que para: %v, pedidos %q", err, h.asked)
				}
				if i == 0 {
					h.linuxChanged = nil
				}
			}
			h.fate = ""
			if c.between != nil {
				c.between(h)
			}
			for i, want := range c.asks {
				h.asked = nil
				err := h.apply(domain.EffectCreate)
				if !slices.Equal(h.asked, want) {
					t.Errorf("install %d: pedidos %q, quer %q", i+1, h.asked, want)
				}
				if last := i == len(c.asks)-1; last && err != nil || !last && !errors.Is(err, domain.ErrNeedsUser) {
					t.Fatalf("install %d: %v", i+1, err)
				}
			}
			if !h.exists() || !slices.Equal(h.linuxChanged, c.linux) {
				t.Errorf("pronta: %v; mudanças no Linux: %q, quer %q", h.exists(), h.linuxChanged, c.linux)
			}
			if !c.by {
				h.trusted("no fim", h.read(swapCert))
				return
			}
			h.trusted("no fim")
			if yes, err := h.linux.CATrusted(context.Background(), h.read(swapCert)); err != nil || !yes {
				t.Errorf("o Linux não confia na nova: %v", err)
			}
		})
	}
}

// A primeira criação recusada não deixa dúvida: a remoção tira a CA do Linux e
// apaga os arquivos, sem pedir administrador.
func TestRemocaoDepoisDaPrimeiraRecusada(t *testing.T) {
	h := newSwapHost(t)
	h.fate = refuses
	if err := h.apply(domain.EffectCreate); !errors.Is(err, domain.ErrNeedsUser) {
		t.Fatalf("create = %v", err)
	}
	cert := h.read(swapCert)
	h.asked = nil
	h.ok(h.apply(domain.EffectDestructive))
	h.trusted("depois da remoção")
	if yes, err := h.linux.CATrusted(context.Background(), cert); yes || err != nil || len(h.asked) != 0 {
		t.Errorf("o Linux confia: %v (%v), pedidos %q", yes, err, h.asked)
	}
	if _, err := h.fs.Stat(swapData + "/ca"); err == nil {
		t.Error("sobrou a pasta da CA")
	}
}

// Com o relógio que voltou, a CA do disco é a que ia sair: ela fica como está,
// sem pedido de administrador.
func TestRetomadaComAPropriaCA(t *testing.T) {
	h := newSwapHost(t)
	h.ok(h.apply(domain.EffectCreate))
	h.ok(h.fs.WriteFile(swapData+"/ca/ca.previous", h.read(swapCert), 0o644))
	h.asked, h.linuxChanged = nil, nil
	h.ok(h.apply(domain.EffectCreate))
	if h.trusted("no fim", h.read(swapCert)); !h.exists() || len(h.asked) != 0 || len(h.linuxChanged) != 0 {
		t.Errorf("pronta: %v, pedidos %q, mudanças no Linux %q", h.exists(), h.asked, h.linuxChanged)
	}
}
