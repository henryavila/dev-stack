package vault

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
)

// cell é um item com duas unidades, K e Z, ou só com K em file e json. O valor "" é
// que a unidade não está lá.
type cell struct {
	*box
	kind string
	r    domain.Resource
}

func newCell(t *testing.T, kind string) cell {
	t.Helper()
	c := cell{newBox(t), kind, ask4(kind, map[string]string{
		kindEnv: ".env", kindFile: "k.pem", kindGlob: "certs/*.pem", kindJSON: "~/k.json",
	}[kind])}
	if kind == kindJSON {
		c.r.Spec["key"] = "k"
	}
	list, err := seal.FormatRecipients(c.to)
	c.ok(err)
	c.put(c.clone()+"/recipients.toml", string(list))
	c.ok(c.MkdirAll(c.clone()+"/.git", 0o700))
	_, err = c.person("s").(*vault).recipients(t.Context(), c.clone()) // a pessoa já é conhecida
	c.ok(err)
	return c
}

// there põe K no cofre.
func (c cell) there(k string) {
	c.t.Helper()
	switch {
	case c.kind == kindEnv && k == "":
		c.vault("item", kindEnv, ".env", "Z=0\n")
	case c.kind == kindEnv:
		c.vault("item", kindEnv, ".env", "Z=0\nK="+k+"\n")
	case c.kind == kindGlob && k == "":
		c.vault("item", kindGlob, "certs/z.pem", "0")
	case c.kind == kindGlob:
		c.vault("item", kindGlob, "certs/z.pem", "0", "certs/k.pem", k)
	case k == "":
		c.vault("outro", kindFile, "outro", "1")
	case c.kind == kindJSON:
		c.vault("item", kindJSON, "~/k.json", `"`+k+`"`)
	default:
		c.vault("item", kindFile, "k.pem", k)
	}
}

func (c cell) dest() string {
	return map[string]string{
		kindEnv: project + "/.env", kindFile: project + "/k.pem", kindGlob: project + "/certs/k.pem", kindJSON: home + "/k.json",
	}[c.kind]
}

// here põe K no destino; "vazio" é o arquivo sem nada.
func (c cell) here(k string) {
	c.t.Helper()
	text := k
	switch {
	case k == "vazio":
		text = ""
	case c.kind == kindEnv && k == "":
		text = "Z=0\n"
	case c.kind == kindEnv:
		text = "Z=0\nK=" + k + "\n"
	case k == "":
		if err := c.Remove(c.dest()); err != nil && !strings.Contains(err.Error(), "no such file") {
			c.t.Fatal(err)
		}
		return
	case c.kind == kindJSON:
		text = `{"k": "` + k + `"}`
	}
	c.put(c.dest(), text)
}

// stored é o K que o cofre tem.
func (c cell) stored() string {
	c.t.Helper()
	items, err := seal.Decrypt([]byte(c.text(c.clone()+"/fixture-a.age")), "fixture-a", c.id)
	c.ok(err)
	for _, it := range items {
		for _, f := range it.Files {
			text := string(f.Data.Reveal())
			switch {
			case it.ID != "item" || strings.HasSuffix(f.Path, "z.pem"):
			case c.kind == kindEnv:
				_, text, _ = strings.Cut(text, "K=")
				text, _, _ = strings.Cut(text, "\n")
				return text
			default:
				return strings.Trim(text, `"`)
			}
		}
	}
	return ""
}

// last leva a máquina ao que a última aplicação deixou. Tudo o que não é "nunca" e
// "aplicado" começa com o Z aplicado e um K da pessoa, que o cofre passa a ter como v1.
func (c cell) last(name string) {
	c.t.Helper()
	apply := func(force bool) error { return c.applied(force) }
	switch name {
	case "nunca":
		if c.kind == kindGlob {
			c.ok(c.MkdirAll(project+"/certs", 0o700))
			c.put(project+"/certs/z.pem", "0")
		}
		return
	case "aplicado":
		c.there("v1")
		c.ok(apply(false))
		return
	case "não enviado", "enviado à mão", "reposição falhou", "gravou e caiu", "primeira caiu":
		c.unsure(name)
		return
	}
	if c.kind == kindEnv || c.kind == kindGlob {
		c.there("")
		c.ok(apply(false))
	}
	c.there("v1")
	c.here("meu")
	switch name {
	case "mantido":
		c.ok(apply(false))
	case "force falhou":
		c.before = func(name string) {
			if name == c.dest() {
				c.dead = 1
			}
		}
		if err := apply(true); !errors.Is(err, errDead) {
			c.t.Fatalf("o --force não morreu: %v", err)
		}
		c.dead, c.before = 0, func(string) {}
	case "edit":
		d, diff, err := c.person("s").Capture(c.t.Context(), ref("", c.r))
		if err != nil || len(diff) != 0 {
			c.t.Fatalf("edit: %v, %v", diff, err)
		}
		c.ok(d.Discard())
	}
	if got := c.text(c.dest()); !strings.Contains(got, "meu") {
		c.t.Fatalf("%s trocou o destino: %q", name, got)
	}
}

func (c cell) applied(force bool) error {
	v := c.person()
	c.ok(v.Refresh(c.t.Context(), repo))
	_, err := v.Apply(c.t.Context(), ref(project, c.r), "", force)
	return err
}

// unsure são as aplicações sem certeza: a de um commit que só depois chega ao remoto, ou
// que nunca chega, a que
// morreu antes de repor o que a pessoa apagou, e a que gravou e morreu antes do registro,
// também na primeira vez, em que só a intenção está nele.
func (c cell) unsure(name string) {
	c.t.Helper()
	switch name {
	case "não enviado", "enviado à mão":
		if c.kind == kindEnv || c.kind == kindGlob {
			c.there("")
			c.ok(c.applied(false))
		}
		c.there("v1")
		sent := c.ahead
		c.ahead = "# branch.ab +1 -0\n"
		c.ok(c.applied(false))
		c.ahead = sent
		if name == "enviado à mão" {
			c.sent = append(c.sent, c.blob())
		}
	case "reposição falhou":
		c.there("v1")
		c.ok(c.applied(false))
		c.here("")
		c.interrupted(name, c.kind == kindEnv)
	case "gravou e caiu", "primeira caiu":
		if name == "gravou e caiu" {
			c.there("v0")
			c.ok(c.applied(false))
		}
		c.there("v1")
		c.interrupted(name, false)
	}
}

// interrupted é o apply que morre: na "reposição falhou", ao gravar o destino; nas outras,
// logo depois.
func (c cell) interrupted(name string, force bool) {
	c.t.Helper()
	wrote := false
	c.before = func(file string) {
		if file == c.dest() == (name == "reposição falhou") && (wrote || file == c.dest()) {
			c.dead = 1
		}
		wrote = wrote || file == c.dest()
	}
	if err := c.applied(force); !errors.Is(err, errDead) {
		c.t.Fatalf("%s: não morreu: %v", name, err)
	}
	c.dead, c.before = 0, func(string) {}
}

// changes diz se a diferença muda o cofre.
func changes(x provider.VaultDiff) bool {
	return x.Change != provider.OnlyHere && x.Change != provider.Behind
}

// capture faz o caminho do --commit --push e resume o que aconteceu.
func (c cell) capture(answers ...string) string {
	c.t.Helper()
	before := c.text(c.clone() + "/fixture-a.age")
	v := c.person(answers...)
	c.ok(v.Refresh(c.t.Context(), repo))
	d, diff, err := v.Capture(c.t.Context(), ref(project, c.r))
	same := func(what string) string {
		if c.text(c.clone()+"/fixture-a.age") != before {
			c.t.Errorf("%s: gravou no cofre", what)
		}
		return what
	}
	if err != nil {
		if strings.Contains(err.Error(), "nem no destino") {
			return same("não há")
		}
		if errors.Is(err, domain.ErrNeedsUser) || !strings.Contains(err.Error(), "mudou aqui e também no cofre") {
			c.t.Errorf("erro = %v", err)
		}
		return same("conflito")
	}
	defer func() { c.ok(d.Discard()) }()
	if !slices.ContainsFunc(diff, changes) {
		for _, what := range []string{provider.OnlyHere, provider.Behind} {
			if slices.ContainsFunc(diff, func(x provider.VaultDiff) bool { return x.Change == what }) {
				return same(map[string]string{provider.OnlyHere: "só aqui", provider.Behind: "atrasado"}[what])
			}
		}
		return same("nada")
	}
	if err := d.Seal(c.t.Context()); err != nil {
		if errors.Is(err, domain.ErrNeedsUser) != (len(answers) == 0) {
			c.t.Errorf("erro = %v", err)
		}
		return same("pergunta")
	}
	c.ok(v.Publish(c.t.Context(), repo, "m", true))
	return "vai"
}
