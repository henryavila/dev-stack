package ca_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// O pedido que o provider não conhece é erro, antes de qualquer efeito.
func TestCAPedido(t *testing.T) {
	odd, named := local(), local()
	odd.Spec = map[string]string{"validade": "1"}
	named.ID = "outra"
	b := newBox(t)
	for what, r := range map[string]domain.Resource{"validade": odd, "outra": named} {
		if _, err := b.observe(r); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("Observe com %s: %v", what, err)
		}
		for _, e := range []domain.Effect{domain.EffectRead, domain.EffectCreate, domain.EffectDestructive} {
			if err := apply(b.ports(), e, r); err == nil || !strings.Contains(err.Error(), what) {
				t.Errorf("%s com %s: %v", e, what, err)
			}
		}
	}
	for _, e := range []domain.Effect{domain.EffectStart, domain.EffectRewrite, *new(domain.Effect)} {
		if err := apply(b.ports(), e, local()); err == nil {
			t.Errorf("efeito %q sem erro", e)
		}
	}
	if err := apply(b.ports(), domain.EffectRead, local()); err != nil {
		t.Errorf("read: %v", err)
	}
	if _, err := b.fs.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("mexeu no host: %v", err)
	}
}

// broken é o disco em que ler um caminho dá erro.
type broken struct {
	mortal
	path string
}

func (f *broken) ReadFile(name string) ([]byte, error) {
	if name == f.path {
		return nil, errDead
	}
	return f.FS.ReadFile(name)
}

// Não conseguir ler não é "não existe": o create não pode trocar a CA por isso.
func TestCAErroDeLeitura(t *testing.T) {
	for _, name := range []string{certFile, keyFile} {
		b := newBox(t)
		b.create()
		before := b.read(keyFile)
		rw := b.ports()
		rw.FS = &broken{mortal{FS: b.fs, at: 99}, name}
		if err := apply(rw, domain.EffectCreate, local()); !errors.Is(err, errDead) || !bytes.Equal(before, b.read(keyFile)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Nenhum erro traz pedaço da chave, em nenhum ponto em que o create ou a
// remoção falham.
func TestCASemVazar(t *testing.T) {
	for at := 1; at <= 12; at++ {
		for _, e := range []domain.Effect{domain.EffectCreate, domain.EffectDestructive} {
			b := newBox(t)
			b.create()
			keys := []string{string(b.read(keyFile))}
			if e == domain.EffectCreate {
				b.clock.Advance(b.untilEnd() - day)
			}
			rw, _ := b.dying(at, false)
			err := apply(rw, e, local())
			if left, readErr := b.fs.ReadFile(keyFile); readErr == nil {
				keys = append(keys, string(left))
			}
			for _, key := range keys {
				if leaks(fmt.Sprintf("%v %+v %#v", err, err, err), key) {
					t.Errorf("%s, falha em %d: o erro traz a chave", e, at)
				}
			}
		}
	}
	b := newBox(t)
	b.create()
	key := b.read(keyFile)
	b.write(keyFile, slices.Concat([]byte("lixo"), key[:len(key)/2]), 0o600)
	b.write(certFile, key, 0o644)
	_, errSee := b.observe(local())
	if text := fmt.Sprintf("%v %v", errSee, apply(b.ports(), domain.EffectDestructive, local())); leaks(text, string(key)) {
		t.Error("o erro do arquivo ilegível traz a chave")
	}
}

// leaks procura no texto cada linha do PEM e os bytes da chave.
func leaks(text, key string) bool {
	for line := range strings.Lines(key) {
		line = strings.TrimSpace(line)
		raw, err := base64.StdEncoding.DecodeString(line)
		if strings.Contains(text, line) || err == nil && strings.Contains(text, string(raw)) {
			return true
		}
	}
	return false
}
