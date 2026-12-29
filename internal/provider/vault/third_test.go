package vault

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/seal"
)

// inProject2 é o mesmo destino, em outro projeto do mesmo escopo.
func (c cell) inProject2() cell {
	r := domain.Resource{Kind: c.r.Kind, ID: "fixture-a/segundo", Spec: map[string]string{}}
	for k, v := range c.r.Spec {
		r.Spec[k] = v
	}
	r.Spec["dir"] = project2
	c.r = r
	c.ok(errors.Join(c.MkdirAll(project2+"/.git", 0o755), c.MkdirAll(project2+"/certs", 0o700)))
	return c
}

// O destino do outro projeto não é o deste com nome novo. O caminho igual no mesmo escopo
// o seal não guarda, e a saída é outro scope: o cofre de cada projeto fica com o seu.
func TestDoisProjetosNoEscopo(t *testing.T) {
	for _, kind := range []string{kindEnv, kindFile, kindGlob} {
		c := newCell(t, kind)
		c.last("aplicado")
		second := c.inProject2()
		c.put(strings.Replace(c.dest(), project, project2, 1), "X=outro\n")
		_, _, err := second.person("s").Capture(t.Context(), ref(project2, second.r))
		refused(t, err, "ponha outro scope")
		if strings.Contains(err.Error(), "volte a esse nome") {
			t.Errorf("%s: %v", kind, err)
		}
		second.r.Spec["scope"] = "fixture-b"
		in := ref(project2, second.r)
		in.Scope = "fixture-b"
		v := second.person("s")
		d, _, err := v.Capture(t.Context(), in)
		c.ok(err)
		c.ok(errors.Join(d.Seal(t.Context()), v.Publish(t.Context(), repo, "m", true), d.Discard()))
		items, err := seal.Decrypt([]byte(c.text(c.clone()+"/fixture-b.age")), "fixture-b", c.id)
		c.ok(err)
		if len(items) != 1 || items[0].ID != "segundo" || string(items[0].Files[0].Data.Reveal()) != "X=outro\n" || c.stored() != "v1" {
			t.Errorf("%s: %d itens, o primeiro tem %q", kind, len(items), c.stored())
		}
	}
	// Com arquivos de nomes diferentes, os dois glob cabem no mesmo escopo.
	c := newCell(t, kindGlob)
	c.last("aplicado")
	second := c.inProject2()
	c.put(project2+"/certs/outro.pem", "outro")
	if got := second.capture(); got != "vai" {
		t.Fatal(got)
	}
	c.here("meu")
	if got := c.capture(); got != "vai" || c.stored() != "meu" || second.capture() != "nada" {
		t.Errorf("%s, %q", got, c.stored())
	}
	items, err := seal.Decrypt([]byte(c.text(c.clone()+"/fixture-a.age")), "fixture-a", c.id)
	c.ok(err)
	i := slices.IndexFunc(items, func(it seal.Item) bool { return it.ID == "segundo" })
	if len(items) != 2 || i < 0 || len(items[i].Files) != 1 || items[i].Files[0].Path != "certs/outro.pem" {
		t.Errorf("%d itens, o do segundo é %d", len(items), i)
	}
}

// Depois de um envio à mão, voltar ao valor de antes ou apagar a chave é mudança daqui, e
// a pergunta não diz que o valor do cofre nunca foi aplicado.
func TestVoltaDepoisDoEnvioAMao(t *testing.T) {
	for _, kind := range kinds() {
		for _, here := range []string{"v1", "outro", ""} {
			start := func() cell {
				c := newCell(t, kind)
				c.last("aplicado")
				sent := c.ahead
				c.ahead = "# branch.ab +1 -0\n"
				c.there("meu")
				c.ok(c.applied(false))
				c.ahead = sent
				c.here(here)
				return c
			}
			c := start()
			want := "pergunta"
			if here == "" && (kind == kindFile || kind == kindJSON) {
				want = "atrasado" // sem o arquivo, o item não sai do cofre
			}
			if got := c.capture(); got != want {
				t.Errorf("%s, aqui %q: %s, quer %s", kind, here, got, want)
			}
			if want != "pergunta" {
				continue
			}
			d, _ := c.begin(c.person(), project)
			refused(t, d.Seal(t.Context()), "mudou depois que esta máquina aplicou")
			if c = start(); c.capture("s") != "vai" || c.stored() != here {
				t.Errorf("%s, aqui %q: com um sim, cofre = %q", kind, here, c.stored())
			}
		}
	}
}

// A chave retirada do cofre e apagada aqui não é edição: as outras mudanças chegam, pelo
// apply e pelo install depois de uma captura.
func TestRetiradaAceitaNaoEEdicao(t *testing.T) {
	for _, captured := range []bool{false, true} {
		c := newCell(t, kindEnv)
		c.vault("item", kindEnv, ".env", "A=1\nB=1\n")
		c.ok(c.apply(c.r))
		c.vault("item", kindEnv, ".env", "A=2\n")
		if captured {
			if got := c.capture(); got != "só aqui" {
				t.Fatal(got)
			}
		}
		c.put(project+"/.env", "A=1\n")
		if captured {
			c.want(c.r, "rewrite")
			c.ok(c.apply(c.r))
		} else {
			c.ok(c.applied(false))
		}
		c.wantText(project+"/.env", "A=2\n")
		c.want(c.r, "ok")
	}
}

// A lembrança do que vai ao cofre é gravada antes do commit: quem morre depois dele, e
// envia à mão, não traz de volta o que outra pessoa retirar.
func TestRegistroAntesDoCommit(t *testing.T) {
	for _, kind := range kinds() {
		c := newCell(t, kind)
		c.there("")
		c.ok(c.MkdirAll(project+"/certs", 0o700))
		c.here("meu")
		seen, commits := false, 0
		c.fake = func(argv []string) host.Result {
			if slices.Contains(argv, "commit") {
				seen, commits = c.record().Known(), commits+1
			}
			fake := c.fake
			defer func() { c.fake = fake }()
			c.fake = nil
			return c.git(host.Call{Argv: argv})
		}
		if got := c.capture(); got != "vai" || commits != 1 || !seen {
			t.Errorf("%s: %s, %d commits, registrado antes %v", kind, got, commits, seen)
		}
	}
}
