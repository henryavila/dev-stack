package main

import "testing"

// rv é o achado do (c) do L-SEC em cada uso de Reveal fora da lista.
const rv = `"L-SEC. Reveal fora da lista"`

const secSinks = `package app

import (
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"

	"example.com/m/internal/domain"
)

type holder struct{ s domain.Secret }

type revealer interface{ Reveal() []byte }

func sinks(s domain.Secret, logger *slog.Logger) {
	fmt.Printf("%v", s)                    // want "L-SEC. valor com Secret passado a fmt.Printf"
	_ = fmt.Sprint(&s)                     // want "L-SEC. valor com Secret"
	fmt.Println([]domain.Secret{s})        // want "L-SEC. valor com Secret"
	fmt.Println(holder{s: s})              // want "L-SEC. valor com Secret"
	slog.Info("m", "k", s)                 // want "L-SEC. valor com Secret"
	_ = slog.Any("k", s)                   // want "L-SEC. valor com Secret"
	_ = logger.With(s)                     // want "L-SEC. valor com Secret"
	log.Print(s)                           // want "L-SEC. valor com Secret"
	_ = errors.New(string(s.Reveal()))     // want "L-SEC. resultado de Reveal passado a errors.New" ` + rv + `
	_ = fmt.Errorf("%v", s)                // want "L-SEC. valor com Secret"
	println(s)                             // want "L-SEC. valor com Secret passado a println"
	_, _ = os.Stderr.Write(s.Reveal())     // want "L-SEC. resultado de Reveal passado a Write" ` + rv + `
	_ = s.Reveal()                         // want ` + rv + `
	f := s.Reveal                          // want ` + rv + `
	g := domain.Secret.Reveal              // want ` + rv + `
	var r revealer = s
	_ = r.Reveal()                         // want ` + rv + `
	_, _ = f, g
	panic(s)                               // want "L-SEC. valor com Secret passado a panic"
}
`

const secSinksTest = `package app

import (
	"fmt"
	"log/slog"
	"testing"

	"example.com/m/internal/domain"
)

func TestSinks(t *testing.T) {
	s := domain.NewSecret([]byte("x"))
	t.Log(s)                                        // want "L-SEC. valor com Secret passado a testing.common.Log"
	t.Errorf("%s", s.Reveal())                      // want "L-SEC. resultado de Reveal" ` + rv + `
	t.Attr("k", string(s.Reveal()))                 // want "L-SEC. resultado de Reveal" ` + rv + `
	t.Run(string(s.Reveal()), func(*testing.T) {})  // want "L-SEC. resultado de Reveal" ` + rv + `
	_, _ = t.Output().Write(s.Reveal())             // want "L-SEC. resultado de Reveal passado a Write" ` + rv + `
	_ = fmt.Sprintf("%v", s)                        // want "L-SEC. valor com Secret"
	slog.Info("m", "k", s)                          // want "L-SEC. valor com Secret"
}
`

const secPlain = `package app

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
)

type plain struct{ v []byte }

func (p plain) Reveal() []byte { return p.v }

func noSecret(p plain) {
	fmt.Printf("%v", p)
	slog.Info("m", "k", p)
	_ = errors.New(string(p.Reveal()))
	_, _ = os.Stderr.Write(p.Reveal())
	f := p.Reveal
	_ = f
	println(p.v)
}
`

const secEqual = `package domain

import "bytes"

func Equal(a, b Secret) bool { return bytes.Equal(a.Reveal(), b.Reveal()) }
`

const secMaskTest = `package domain_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"testing"

	"example.com/m/internal/domain"
)

func TestMask(t *testing.T) {
	s := domain.NewSecret([]byte("x"))
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("m", "k", s)
	if fmt.Sprintf("%v", s) == "x" || !bytes.Equal(s.Reveal(), []byte("x")) {
		t.Fail()
	}
}
`

const secDeliver = `package deliver

import (
	"fmt"
	"io"

	"example.com/m/internal/domain"
)

func Deliver(w io.Writer, s domain.Secret) {
	_, _ = w.Write(s.Reveal())
	_, _ = io.WriteString(w, string(s.Reveal()))
	fmt.Println(string(s.Reveal())) // want "L-SEC. resultado de Reveal passado a fmt.Println"
}
`

func TestSec(t *testing.T) {
	c := newConfig(fixtureModule, []string{"internal/deliver"})
	checkLint(t, newSec(c), map[string]string{
		"internal/app/sinks.go":        secSinks,
		"internal/app/sinks_test.go":   secSinksTest,
		"internal/app/plain.go":        secPlain,
		"internal/domain/equal.go":     secEqual,
		"internal/domain/mask_test.go": secMaskTest,
		"internal/deliver/deliver.go":  secDeliver,
	})
}

// O pacote fora da lista não lê segredo nem para escrever.
func TestSecEmptyList(t *testing.T) {
	checkLint(t, newSec(fixtureConfig()), map[string]string{
		"internal/deliver/deliver.go": `package deliver

import (
	"io"

	"example.com/m/internal/domain"
)

func Deliver(w io.Writer, s domain.Secret) {
	_, _ = w.Write(s.Reveal()) // want "L-SEC. resultado de Reveal passado a Write" ` + rv + `
}
`,
	})
}

// A lista do produto (ADR 0031): só o seal e o provider/vault leem segredo.
func TestSecProductList(t *testing.T) {
	const read = "import \"example.com/m/internal/domain\"\n\nfunc Read(s domain.Secret) []byte { return s.Reveal() }"
	files := map[string]string{
		"internal/seal/a.go":           "package seal\n\n" + read + "\n",
		"internal/provider/vault/a.go": "package vault\n\n" + read + "\n",
	}
	for dir, name := range map[string]string{
		"internal/provider": "provider", "internal/provider/tool": "tool", "internal/app": "app",
		"internal/seal/sub": "sub", "cmd/devstack": "devstack",
	} {
		files[dir+"/a.go"] = "package " + name + "\n\n" + read + " // want " + rv + "\n"
	}
	checkLint(t, newSec(newConfig(fixtureModule, defaultConfig().revealDirs)), files)
}
