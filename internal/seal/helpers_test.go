package seal_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

// sentinel é o valor que nenhum erro pode mostrar.
const sentinel = "valor-sentinela-7f3a"

// scope é o escopo dos cofres de teste.
const scope = "fixture-a"

// wantErr confere que o erro existe, cita sub, não traz o sentinela e
// cabe em 1 KiB.
func wantErr(t *testing.T, err error, sub string) {
	t.Helper()
	if err == nil {
		t.Fatalf("sem erro; esperado um que cite %q", sub)
	}
	if strings.Contains(err.Error(), sentinel) {
		t.Fatal("o erro mostra o valor")
	}
	if n := len(err.Error()); n > 1024 {
		t.Fatalf("o erro tem %d bytes", n)
	}
	if !strings.Contains(err.Error(), sub) {
		t.Fatalf("erro %q não cita %q", err, sub)
	}
}

// Um par X25519, o tipo antigo do age, criado só para estes testes.
const (
	classicKey      = "age1tfrjeq6k3cx3fj9fanqt7nh3z09h5w7k0fxg2whnhpuzeuta4deqz6736n"
	classicIdentity = "AGE-SECRET-KEY-" + "1C64TC8SSXLPGGSK69FSSY4M552LKKFR3EHY7VXK75EAXTU3F97DQZD369J"
	classicError    = "chave de um tipo antigo: crie outra com devstack identity new"
)

// person é uma identidade de teste com a linha dela no recipients.toml.
type person struct {
	id  domain.Secret
	row seal.Recipient
}

// people cria uma pessoa por nome; a primeira é a de recuperação.
func people(t *testing.T, names ...string) []person {
	t.Helper()
	var out []person
	for i, n := range names {
		id, public, err := seal.NewIdentity()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, person{id, seal.Recipient{Name: n, Key: public, Recovery: i == 0}})
	}
	return out
}

func rows(ps ...person) []seal.Recipient {
	var out []seal.Recipient
	for _, p := range ps {
		out = append(out, p.row)
	}
	return out
}

// envelope cifra um texto puro qualquer, como faria uma pessoa da lista com
// o próprio programa.
func envelope(t *testing.T, plain []byte, to age.Recipient) []byte {
	t.Helper()
	var raw bytes.Buffer
	w, err := age.Encrypt(&raw, to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return armored(t, raw.Bytes())
}

func armored(t *testing.T, raw []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	a := armor.NewWriter(&out)
	if _, err := a.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func unarmored(t *testing.T, b []byte) []byte {
	t.Helper()
	raw, err := io.ReadAll(armor.NewReader(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
