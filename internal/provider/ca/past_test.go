package ca_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

const pastFile = dir + "/ca.previous"

// Sem o certificado, a troca não sabe em que CA o host confia. Se ela para no
// meio, a remoção espera pelo create, e nenhuma das duas fica.
func TestCATrocaSemCertificado(t *testing.T) {
	for name, lose := range map[string]func(b box) error{
		"certificado": func(b box) error { return b.fs.Remove(certFile) },
		"os dois":     func(b box) error { return errors.Join(b.fs.Remove(certFile), b.fs.Remove(keyFile)) },
	} {
		for _, late := range []bool{false, true} {
			for at, done := 1, false; !done; at++ {
				b := newBox(t)
				b.create()
				old := b.read(certFile)
				b.ok(lose(b))
				rw, m := b.dying(at, late)
				_ = apply(rw, domain.EffectCreate, local())
				done = m.n < at
				// Morto antes do primeiro arquivo, não há rastro de CA para a remoção olhar.
				left, err := b.fs.ReadDir(dir)
				b.ok(err)
				left = slices.DeleteFunc(left, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), ".devstack-") })
				err = apply(b.ports(), domain.EffectDestructive, local())
				if b.trusts(old) && err == nil && len(left) != 0 {
					t.Errorf("sem %s, morte em %d: a remoção disse que terminou, e a CA velha ficou", name, at)
				}
				if err != nil && !strings.Contains(err.Error(), "devstack install") {
					t.Errorf("sem %s, morte em %d: %v", name, at, err)
				}
				b.create()
				b.ok(apply(b.ports(), domain.EffectDestructive, local()))
				if b.trusts(old) {
					t.Errorf("sem %s, morte em %d: sobrou a CA velha", name, at)
				}
			}
		}
	}
}

// O relógio que se adiantou e voltou no meio da troca faz a CA de antes servir
// de novo: ela fica, com a confiança.
func TestCATrocaComRelogioQueVolta(t *testing.T) {
	b := newBox(t)
	b.create()
	old := b.read(certFile)
	ahead := b.untilEnd() - day
	b.clock.Advance(ahead)
	for range 2 { // a troca que recomeça não repete a CA na lista
		rw, _ := b.dying(2, true) // o MkdirAll e o ca.previous
		_ = apply(rw, domain.EffectCreate, local())
	}
	if !bytes.Equal(b.read(pastFile), old) {
		t.Fatalf("ca.previous = %q", b.read(pastFile))
	}
	b.clock.Advance(-ahead)
	b.exists("com a troca aberta", false)
	b.create()
	b.exists("depois", true)
	if !bytes.Equal(b.read(certFile), old) {
		t.Error("trocou a CA que serve")
	}
}

// O ca.previous estragado não vira "não havia nenhuma": a remoção espera pelo
// create, que o tira.
func TestCAPreviousEstragado(t *testing.T) {
	b := newBox(t)
	b.create()
	cert := b.read(certFile)
	for name, text := range map[string][]byte{
		"vazio": {}, "texto": []byte("x"), "cortado": cert[:len(cert)/2], "texto a mais": slices.Concat(cert, []byte("x")),
		"não é certificado": []byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"),
	} {
		b := newBox(t)
		b.create()
		b.write(pastFile, text, 0o644)
		b.exists(name, false)
		if err := apply(b.ports(), domain.EffectDestructive, local()); err == nil || !strings.Contains(err.Error(), "parou no meio") {
			t.Errorf("%s: remoção = %v", name, err)
		}
		b.create()
		b.exists(name+", depois", true)
		b.ok(apply(b.ports(), domain.EffectDestructive, local()))
	}
}

// Não conseguir ler o ca.previous é erro, e a CA fica como está.
func TestCAPreviousIlegivel(t *testing.T) {
	b := newBox(t)
	b.create()
	rw := b.ports()
	rw.FS = &broken{mortal{FS: b.fs, at: 99}, pastFile}
	for _, e := range []domain.Effect{domain.EffectCreate, domain.EffectDestructive} {
		if err := apply(rw, e, local()); !errors.Is(err, errDead) {
			t.Errorf("%s: %v", fmt.Sprint(e), err)
		}
	}
	b.exists("depois", true)
}

// A troca parou depois da CA nova, e o certificado dela se perdeu também: a
// remoção espera pelo create, ainda que o ca.previous diga qual era a velha.
func TestCATrocaQuePerdeANova(t *testing.T) {
	for name, again := range map[string]bool{"logo": false, "depois de outra troca que parou": true} {
		b := newBox(t)
		b.create()
		b.clock.Advance(b.untilEnd() - day)
		rw, _ := b.dying(5, true) // até o TrustCA, inclusive
		_ = apply(rw, domain.EffectCreate, local())
		lost := b.read(certFile)
		b.ok(errors.Join(b.fs.Remove(certFile), b.fs.Remove(keyFile)))
		if again {
			rw, _ := b.dying(4, true) // até o certificado
			_ = apply(rw, domain.EffectCreate, local())
		}
		err := apply(b.ports(), domain.EffectDestructive, local())
		if !b.trusts(lost) || err == nil || !strings.Contains(err.Error(), "devstack install") {
			t.Errorf("%s: remoção = %v, confia na perdida: %v", name, err, b.trusts(lost))
		}
		b.create()
		b.ok(apply(b.ports(), domain.EffectDestructive, local()))
		if b.trusts(lost) {
			t.Errorf("%s: sobrou a CA perdida", name)
		}
	}
}

// A remoção com uma troca aberta, morta em cada mudança, continua de onde parou.
func TestCARemocaoComTrocaAberta(t *testing.T) {
	for _, late := range []bool{false, true} {
		for at, done := 1, false; !done; at++ {
			b := newBox(t)
			b.create()
			b.clock.Advance(b.untilEnd() - day)
			old := b.read(certFile)
			rw, _ := b.dying(5, false) // antes do TrustCA
			_ = apply(rw, domain.EffectCreate, local())
			rw, m := b.dying(at, late)
			_ = apply(rw, domain.EffectDestructive, local())
			done = m.n < at
			b.ok(apply(b.ports(), domain.EffectDestructive, local()))
			if _, err := b.fs.Stat(dir); !errors.Is(err, fs.ErrNotExist) || b.trusts(old) {
				t.Errorf("morte em %d: pasta %v, confia na velha: %v", at, err, b.trusts(old))
			}
		}
	}
}
