package vault

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
)

func kinds() []string { return []string{kindEnv, kindFile, kindGlob, kindJSON} }

// asks guarda as perguntas e responde sempre o mesmo.
type asks struct {
	host.Prompt
	yes  bool
	text []string
}

func (a *asks) Interactive() bool { return true }

func (a *asks) Confirm(_ context.Context, text string) (bool, error) {
	a.text = append(a.text, text)
	return a.yes, nil
}

// O valor de um commit que o remoto não tem não conta como aplicado: o apply seguinte
// não o troca, nem com o cofre de outra pessoa, e o --force guarda cópia.
func TestApplyDeCommitNaoEnviado(t *testing.T) {
	for _, kind := range kinds() {
		c := newCell(t, kind)
		c.there("v1")
		c.ok(c.applied(false))
		c.here("meu")
		sent := c.ahead
		c.there("meu")
		c.ahead = "# branch.ab +1 -0\n"
		c.ok(c.applied(false))
		if got := c.see(c.r); !strings.Contains(got, "não tinha sido enviado") {
			t.Errorf("%s: sem o aviso: %q", kind, got)
		}
		c.ahead = sent
		mine := c.text(c.dest())
		for _, k := range []string{"v1", "v3"} {
			c.there(k)
			for range 2 {
				c.ok(c.applied(false))
				if c.text(c.dest()) != mine {
					t.Fatalf("%s: o apply trocou o valor daqui: %q", kind, c.text(c.dest()))
				}
			}
			// O install também não, e não se repete.
			if err := c.apply(c.r); err != nil && !errors.Is(err, errEdited) {
				t.Error(err)
			}
			c.want(c.r, "ok, …")
		}
		c.ok(c.applied(true))
		if c.text(c.dest()) == mine || !strings.Contains(c.copied(), "meu") {
			t.Errorf("%s: o --force não trocou, ou não copiou", kind)
		}
		// Depois do envio, o destino igual volta a acompanhar o cofre.
		c.here("meu")
		c.there("meu")
		c.ok(c.applied(false))
		c.there("v4")
		c.want(c.r, "rewrite")
		c.ok(c.applied(false))
		c.want(c.r, "ok")
	}
}

// copied é o que há na pasta das cópias.
func (b *box) copied() string { return (&machine{box: b}).copies() }

// O install que acha o destino inteiro da pessoa anota o cofre que viu, sem falhar.
func TestInstallDestinoDaPessoa(t *testing.T) {
	for _, kind := range []string{kindFile, kindGlob, kindJSON} {
		c := newCell(t, kind)
		c.there("v1")
		c.ok(c.MkdirAll(project+"/certs", 0o700))
		c.here("meu")
		c.ok(c.applied(false)) // o registro sabe do v1, e que ele não foi aceito
		c.here("v1")
		c.there("v2")
		c.want(c.r, "rewrite")
		c.ok(c.apply(c.r))
		c.want(c.r, "ok, …")
		if !strings.Contains(c.text(c.dest()), "v1") {
			t.Errorf("%s: %q", kind, c.text(c.dest()))
		}
	}
}

// O que outra pessoa tirou do cofre não volta sozinho, também quando só a intenção
// ficou no registro e um apply já viu a retirada, e com o repositório escrito de outro jeito.
func TestRetiradaDepoisDoApply(t *testing.T) {
	for _, url := range []string{repo, "dono/nome", "https://GitHub.com/Dono/Nome"} {
		for _, name := range []string{"aplicado", "gravou e caiu", "primeira caiu"} {
			c := newCell(t, kindGlob)
			c.last(name)
			c.there("")
			c.ok(c.applied(false))
			if rec := c.record(); rec.Known() || rec.Gone["certs/k.pem"] == "" {
				t.Errorf("%s: registro = %+v", name, rec)
			}
			c.r.Spec["repo"] = url
			if got := c.capture(); got != "só aqui" {
				t.Errorf("%s, %s: %s", name, url, got)
			}
		}
	}
}

func (c cell) record() vaultdisk.Record {
	c.t.Helper()
	b, err := (reader{fs: c, data: data}).readBook()
	c.ok(err)
	id := c.dest()
	if c.kind == kindJSON {
		id += "\nk"
	}
	return b.Targets[id]
}

// O registro de outro repositório ou escopo não diz nada deste cofre.
func TestCapturaDeOutroCofre(t *testing.T) {
	for _, kind := range kinds() {
		for _, here := range []string{"v1", ""} {
			c := newCell(t, kind)
			c.there("v1")
			c.r.Spec["scope"] = "fixture-b"
			from, to := c.clone()+"/fixture-a.age", c.clone()+"/fixture-b.age"
			items, err := seal.Decrypt([]byte(c.text(from)), "fixture-a", c.id)
			c.ok(err)
			other, err := seal.Encrypt("fixture-b", items, c.to)
			c.ok(err)
			c.put(to, string(other))
			c.ok(c.applied(false))
			c.r.Spec["scope"] = "fixture-a"
			c.here(here)
			want := "atrasado" // apagado aqui, mas aplicado de outro cofre
			if here != "" {
				c.there("v2")
				want = "pergunta"
			}
			if got := c.capture(); got != want {
				t.Errorf("%s, aqui %q: %s, quer %s", kind, here, got, want)
			}
		}
	}
}

// As duas saídas do que foi retirado, seguidas até o fim: o sim no terminal o devolve,
// e tirá-lo do destino aceita a retirada.
func TestRetiradaDuasSaidas(t *testing.T) {
	for _, kind := range kinds() {
		start := func(here string) cell {
			c := newCell(t, kind)
			c.last("aplicado")
			c.there("")
			c.here(here)
			return c
		}
		for _, here := range []string{"v1", "meu"} { // o mesmo valor, e um novo
			for _, yes := range []bool{true, false} {
				c, p := start(here), &asks{yes: yes}
				got := c.answered(p)
				if text := strings.Join(p.text, "; "); !strings.Contains(text, "item: ") || !strings.Contains(text, "do cofre") {
					t.Errorf("%s: pergunta = %q", kind, text)
				}
				if yes && (got != "vai" || c.stored() != here || c.capture() != "nada") || !yes && c.stored() != "" {
					t.Errorf("%s, %s, sim %v: %s, cofre = %q", kind, here, yes, got, c.stored())
				}
			}
			c := start(here)
			c.here("")
			_, diff, err := c.person().Capture(t.Context(), ref(project, c.r))
			if whole := kind == kindFile || kind == kindJSON; len(diff) != 0 || whole != (err != nil) ||
				whole && !strings.Contains(err.Error(), "tire-o do devstack.toml") {
				t.Errorf("%s: aceita a retirada: %v, %v", kind, diff, err)
			}
		}
		// Sem terminal, o erro do valor novo não manda usar o --force, que não resolve.
		c := start("meu")
		d, _ := c.begin(c.person(), project)
		err := d.Seal(t.Context())
		if !errors.Is(err, domain.ErrNeedsUser) || !strings.Contains(err.Error(), "para aceitar a retirada, tire ") ||
			strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), "item: ") {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

// answered é o caminho do capture num terminal em que o editor não muda nada.
func (c cell) answered(p host.Prompt) string {
	c.t.Helper()
	v := c.asking(p)
	d, diff, err := v.Capture(c.t.Context(), ref(project, c.r))
	c.ok(err)
	defer func() { c.ok(d.Discard()) }()
	if !slices.ContainsFunc(diff, changes) {
		return "nada"
	}
	if err := d.Seal(c.t.Context()); err != nil {
		return "não"
	}
	c.ok(v.Publish(c.t.Context(), repo, "m", true))
	return "vai"
}

// A dúvida que o --force resolve: a instrução, seguida, fica com o do cofre e a cópia.
func TestDuvidaSegueOForce(t *testing.T) {
	for _, kind := range kinds() {
		c := newCell(t, kind)
		c.there("v1")
		c.ok(c.MkdirAll(project+"/certs", 0o700))
		c.here("meu")
		d, _ := c.begin(c.person(), project)
		refused(t, d.Seal(t.Context()), "devstack vault apply --force --item item")
		c.ok(c.applied(true))
		if got := c.capture(); got != "nada" || !strings.Contains(c.text(c.dest()), "v1") || !strings.Contains(c.copied(), "meu") {
			t.Errorf("%s: %s, %q", kind, got, c.text(c.dest()))
		}
	}
}

// O destino que esta máquina aplicou com outro nome: a captura recusa e diz o nome
// antigo, que volta a servir.
func TestItemRenomeado(t *testing.T) {
	for _, kind := range kinds() {
		c := newCell(t, kind)
		c.last("aplicado")
		c.here("meu")
		r := c.r
		r.ID, r.Spec = "fixture-a/novo", map[string]string{}
		for k, v := range c.r.Spec {
			r.Spec[k] = v
		}
		if kind == kindJSON {
			r.Spec["item"] = "novo"
		}
		for _, dir := range []string{project, ""} {
			_, _, err := c.person("s").Capture(t.Context(), ref(dir, r))
			refused(t, err, `"item"`)
		}
		if got := c.capture(); got != "vai" || c.stored() != "meu" {
			t.Errorf("%s: com o nome antigo: %s, %q", kind, got, c.stored())
		}
		// O nome antigo saiu do cofre, e outro item tem o caminho: não é o renomeado.
		if kind == kindFile {
			c.vault("segundo", kind, "k.pem", "v1")
			_, _, err := c.person("s").Capture(t.Context(), ref(project, r))
			refused(t, err, "ponha outro scope")
		}
	}
	// Outra key do mesmo documento, que ninguém aplicou, é um item novo.
	c := newCell(t, kindJSON)
	c.there("v1")
	c.put(c.dest(), `{"k": "v1", "z": "1"}`)
	r := ask4(kindJSON, "~/k.json", "key", "z", "item", "novo")
	if _, diff, err := c.person().Capture(t.Context(), ref(project, r)); err != nil || seen(diff) != "z: nova" {
		t.Errorf("outra key: %q, %v", seen(diff), err)
	}
}

// flat é o disco que não guarda permissão.
func (b *box) flat(mode fs.FileMode) { b.mode = mode }

// No disco que não guarda permissão, o destino vale como aplicado, com aviso, e não é
// regravado em laço; quando ele passa a guardar, o arquivo é fechado.
func TestDiscoSemPermissao(t *testing.T) {
	for _, kind := range kinds() {
		c := newCell(t, kind)
		c.flat(0o777)
		c.there("v1")
		c.ok(c.apply(c.r))
		c.want(c.r, "ok, o disco de …")
		n := c.n
		c.ok(c.applied(false))
		if got := c.see(c.r); strings.Contains(got, "chmod") || c.wrote(n, c.dest()) {
			t.Errorf("%s: %q, regravou %v", kind, got, c.wrote(n, c.dest()))
		}
		c.there("v2")
		c.want(c.r, "rewrite")
		c.ok(c.apply(c.r))
		c.want(c.r, "ok, o disco de …")
		c.flat(0)
		if kind == kindGlob {
			c.put(project+"/certs/z.pem", "0")
		}
		c.ok(c.FS.WriteFile(c.dest(), []byte(c.text(c.dest())), 0o640))
		c.want(c.r, "rewrite")
		c.ok(c.apply(c.r))
		c.want(c.r, "ok")
		if info, err := c.Lstat(c.dest()); err != nil || info.Mode() != 0o600 {
			t.Errorf("%s: %v, %v", kind, info.Mode(), err)
		}
		// Aberto de novo pela pessoa, com o modo que o disco dava, volta a ser fechado.
		c.ok(c.FS.WriteFile(c.dest(), []byte(c.text(c.dest())), 0o777))
		c.want(c.r, "rewrite")
	}
}

// O editado que nunca foi aplicado fica como está, com o aviso, também em 0640.
func TestAbertoNuncaAplicado(t *testing.T) {
	for _, kind := range kinds() {
		c := newCell(t, kind)
		c.there("v1")
		c.ok(c.MkdirAll(project+"/certs", 0o700))
		c.here("meu")
		if kind == kindGlob {
			c.put(project+"/certs/z.pem", "0")
		}
		text := c.text(c.dest())
		c.ok(c.FS.WriteFile(c.dest(), []byte(text), 0o640))
		if got := c.see(c.r); !strings.Contains(got, "chmod 600") || !strings.Contains(got, "nunca aplicado") {
			t.Errorf("%s: %q", kind, got)
		}
	}
}
