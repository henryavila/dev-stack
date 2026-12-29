package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/provider/vault"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// dying é o processo que morre ao chegar ao comando at do git.
type dying struct {
	host.Exec
	at string
}

var errDying = errors.New("o processo morreu")

func (d dying) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if slices.Contains(c.Argv, d.at) {
		return host.Result{}, errDying
	}
	return d.Exec.Run(ctx, c)
}

// target é um item de um tipo, com a unidade K e, no .env e no glob, outra que fica.
type target struct {
	captor
	kind, key string
}

func newTarget(t *testing.T, kind string) target {
	t.Helper()
	c := target{newCaptor(t, "A=0\n"), kind, map[string]string{"env-file": "K", "file": "certs/chave", "glob": "certs/k.pem", "json": "conta"}[kind]}
	putFile(t, c.dir+"/.env", "A=1\n")
	if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil { // e aceita as pessoas
		t.Fatal(err)
	}
	switch kind {
	case "file":
		c.ref.Items = []domain.Resource{c.item("fixture-a/chave", kind, "certs/chave")}
	case "json":
		c.ref.Items = []domain.Resource{c.item("~/.conta.json#conta", kind, "~/.conta.json", "key", "conta", "item", "conta")}
	case "glob":
		c.ref.Items = []domain.Resource{c.item("fixture-a/pems", kind, "certs/*.pem")}
		putFile(t, c.dir+"/certs/a.pem", "fica")
		c.sends(t, "certs/a.pem: nova")
	}
	return c
}

// put põe K no destino; "" a apaga.
func (c target) put(t *testing.T, value string) {
	t.Helper()
	switch {
	case c.kind == "env-file" && value == "":
		putFile(t, c.dir+"/.env", "A=1\n")
	case c.kind == "env-file":
		putFile(t, c.dir+"/.env", "A=1\nK="+value+"\n")
	case c.kind == "json":
		putFile(t, c.home+"/.conta.json", `{"conta": "`+value+`"}`)
	case value == "":
		if err := os.Remove(c.dir + "/" + c.key); err != nil {
			t.Fatal(err)
		}
	default:
		putFile(t, c.dir+"/"+c.key, value)
	}
}

// sends captura sem terminal, com envio, e confere a diferença.
func (c target) sends(t *testing.T, want string) {
	t.Helper()
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), true); err != nil || diff != want {
		t.Errorf("%s: diferença = %q, quer %q; %v", c.kind, diff, want, err)
	}
}

// dies captura, e o processo morre ao chegar ao comando at do git.
func (c target) dies(t *testing.T, at string) {
	t.Helper()
	ports := c.ports()
	ports.Prompt, ports.Clock, ports.Exec = testkit.NewPrompt(), real.NewClock(), dying{ports.Exec, at}
	_, err := c.capture(t, vault.NewVault(ports, nil), true)
	if at == "push" { // o Push não mostra o erro do git: o commit ficou no clone
		fails(t, err, "não foi enviado")
	} else {
		fails(t, err, "git "+at)
	}
}

// elsewhere é outra pessoa que grava no remoto sem mexer no cofre.
func (c target) elsewhere(t *testing.T) {
	t.Helper()
	c.git(t, c.work, "pull", "-q", "--ff-only", "origin", "main")
	putFile(t, c.work+"/notas", "1")
	c.git(t, c.work, "add", "notas")
	c.git(t, c.work, "commit", "-qm", "notas")
	c.git(t, c.work, "push", "-q", "origin", "HEAD")
}

// lost são os jeitos de o commit da captura nunca chegar ao remoto.
func lost() map[string]func(t *testing.T, c target) {
	undo := func(t *testing.T, c target) { t.Helper(); c.git(t, c.clone(t), "reset", "-q", "--hard", "@{upstream}") }
	return map[string]func(t *testing.T, c target){
		"o commit falhou e foi desfeito": func(t *testing.T, c target) {
			lock := c.clone(t) + "/.git/refs/heads/main.lock"
			putFile(t, lock, "")
			_, err := c.capture(t, c.vault(testkit.NewPrompt()), true)
			fails(t, err, "git commit")
			if err := os.Remove(lock); err != nil {
				t.Fatal(err)
			}
			undo(t, c)
		},
		"o remoto andou e o clone foi movido": func(t *testing.T, c target) {
			v := c.vault(testkit.NewPrompt())
			draft, _, err := v.Capture(t.Context(), c.ref)
			if err != nil {
				t.Fatal(err)
			}
			c.elsewhere(t)
			if err := errors.Join(draft.Seal(t.Context()), draft.Discard()); err != nil {
				t.Fatal(err)
			}
			fails(t, v.Publish(t.Context(), c.repo, "cofre", true), "o remoto andou")
			if err := os.Rename(c.clone(t), c.root+"/guardada"); err != nil {
				t.Fatal(err)
			}
		},
		"caiu entre a pendência e o commit": func(t *testing.T, c target) { c.dies(t, "add"); undo(t, c) },
		"caiu entre o commit e o envio":     func(t *testing.T, c target) { c.dies(t, "push"); undo(t, c) },
	}
}

// O que a pessoa apagou, numa captura que não chegou ao remoto, continua apagado: o apply
// sem --force não o repõe no .env, e a captura seguinte diz que saiu.
func TestApagadoSemChegarAoRemoto(t *testing.T) {
	for name, lose := range lost() {
		for _, kind := range []string{"env-file", "glob"} {
			t.Run(kind+", "+name, func(t *testing.T) {
				t.Parallel()
				c := newTarget(t, kind)
				c.put(t, "1")
				c.sends(t, c.key+": nova")
				c.put(t, "")
				lose(t, c)
				if kind == "env-file" {
					v := c.vault(testkit.NewPrompt())
					if err := v.Refresh(t.Context(), c.repo); err != nil {
						t.Fatal(err)
					}
					if _, err := v.Apply(t.Context(), c.ref, "", false); err != nil {
						t.Fatal(err)
					}
					if got := fileText(t, c.dir+"/.env"); got != "A=1\n" {
						t.Errorf("o apply repôs a chave: %q", got)
					}
				}
				c.sends(t, c.key+": saiu")
			})
		}
	}
}

// O que só esteve num commit que não chegou é novo, com o mesmo valor ou com outro.
func TestNovoSemChegarAoRemoto(t *testing.T) {
	for name, lose := range lost() {
		for _, kind := range []string{"env-file", "file", "glob", "json"} {
			t.Run(kind+", "+name, func(t *testing.T) {
				t.Parallel()
				for _, then := range []string{"1", "2"} {
					c := newTarget(t, kind)
					c.put(t, "1")
					lose(t, c)
					c.put(t, then)
					c.sends(t, c.key+": nova")
				}
			})
		}
	}
}

// Quem cai antes do commit, ou antes do envio, e o termina à mão não traz de volta o que
// outra pessoa tira depois.
func TestCaiuEEnviouAMao(t *testing.T) {
	for _, at := range []string{"add", "push"} {
		for _, kind := range []string{"env-file", "file", "glob", "json"} {
			t.Run(kind+", "+at, func(t *testing.T) {
				t.Parallel()
				c := newTarget(t, kind)
				c.put(t, "1")
				c.dies(t, at)
				clone := c.clone(t)
				if at == "add" {
					c.git(t, clone, "commit", "-qam", "à mão")
				}
				c.git(t, clone, "push", "-q", "origin", "HEAD")
				c.git(t, c.work, "pull", "-q", "--ff-only", "origin", "main")
				c.git(t, c.work, "checkout", "-q", "HEAD~1", "--", "fixture-a.age")
				c.git(t, c.work, "commit", "-qm", "retira")
				c.git(t, c.work, "push", "-q", "origin", "HEAD")
				c.sends(t, c.key+": "+provider.OnlyHere)
				c.put(t, "2")
				_, err := c.capture(t, c.vault(testkit.NewPrompt()), true)
				if !errors.Is(err, domain.ErrNeedsUser) || !strings.Contains(err.Error(), "foi retirada do cofre") {
					t.Errorf("com outro valor: %v", err)
				}
			})
		}
	}
}
