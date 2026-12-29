package vault

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/testkit"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

// git é o do clone: limpo, com quem faz o commit e nada por enviar.
func (b *box) git(c host.Call) host.Result {
	out := ""
	switch {
	case slices.Contains(c.Argv, "config"):
		out = "x"
	case slices.Contains(c.Argv, "rev-list"):
		out = "0"
	}
	return host.Result{Stdout: []byte(out)}
}

func (b *box) clone() string {
	dir, err := vaultgit.Dir(data, repo)
	b.ok(err)
	return dir
}

type ticking struct{}

func (ticking) Now() time.Time { return time.Date(2026, 12, 29, 1, 2, 3, 0, time.UTC) }

// person são os verbos numa máquina com as respostas dadas; sem nenhuma, sem terminal.
func (b *box) person(answers ...string) provider.Vault {
	return b.asking(testkit.NewPrompt(answers...))
}

func (b *box) asking(p host.Prompt) provider.Vault {
	return NewVault(host.Ports{FS: b, Exec: b, Clock: ticking{}, Prompt: p, Data: data, Home: home}, []string{"ed"})
}

func ref(dir string, items ...domain.Resource) provider.VaultRef {
	return provider.VaultRef{Project: "fixture-a", Dir: dir, Repo: repo, Scope: "fixture-a", Items: items}
}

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
	apply := func(force bool) error {
		_, err := c.person().Apply(c.t.Context(), ref(project, c.r), "", force)
		return err
	}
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

// capture faz o caminho do --commit --push e resume o que aconteceu.
func (c cell) capture(answers ...string) string {
	c.t.Helper()
	before := c.text(c.clone() + "/fixture-a.age")
	v := c.person(answers...)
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
	if len(diff) == 0 {
		return same("nada")
	}
	if diff[0].Change == provider.OnlyHere {
		return same("só aqui")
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

// captureTable é a tabela do ADR 0031, item 7: a última aplicação, o destino, o cofre e
// o resultado em env-file, file, glob e json.
const captureTable = `aplicado | v1 | v1 | nada | nada | nada | nada
aplicado | v1 | v2 | nada | nada | nada | nada
aplicado | v1 | - | só aqui | só aqui | só aqui | só aqui
aplicado | v2 | v2 | nada | nada | nada | nada
aplicado | meu | v1 | vai | vai | vai | vai
aplicado | meu | v2 | conflito | conflito | conflito | conflito
aplicado | meu | - | pergunta | pergunta | pergunta | pergunta
aplicado | - | v1 | vai | nada | vai | nada
aplicado | - | v2 | conflito | nada | nada | nada
aplicado | - | - | nada | não há | nada | não há
aplicado | vazio | v1 | pergunta | pergunta | pergunta | nada
aplicado | vazio | v2 | conflito | conflito | conflito | nada
aplicado | vazio | - | pergunta | pergunta | pergunta | não há
nunca | v1 | v1 | nada | nada | nada | nada
nunca | v1 | v2 | pergunta | pergunta | pergunta | pergunta
nunca | v1 | - | vai | vai | vai | vai
nunca | v2 | v2 | nada | nada | nada | nada
nunca | meu | v1 | pergunta | pergunta | pergunta | pergunta
nunca | meu | v2 | pergunta | pergunta | pergunta | pergunta
nunca | meu | - | vai | vai | vai | vai
nunca | - | v1 | nada | nada | nada | nada
nunca | - | v2 | nada | nada | nada | nada
nunca | - | - | nada | não há | nada | não há
nunca | vazio | v1 | nada | pergunta | pergunta | nada
nunca | vazio | v2 | nada | pergunta | pergunta | nada
nunca | vazio | - | nada | vai | vai | não há
mantido | v1 | v1 | nada | nada | nada | nada
mantido | v1 | v2 | pergunta | pergunta | pergunta | pergunta
mantido | v1 | - | só aqui | vai | só aqui | vai
mantido | v2 | v2 | nada | nada | nada | nada
mantido | meu | v1 | pergunta | pergunta | pergunta | pergunta
mantido | meu | v2 | pergunta | pergunta | pergunta | pergunta
mantido | meu | - | pergunta | vai | pergunta | vai
mantido | - | v1 | nada | nada | nada | nada
mantido | - | v2 | nada | nada | nada | nada
mantido | - | - | nada | não há | nada | não há
mantido | vazio | v1 | pergunta | pergunta | pergunta | nada
mantido | vazio | v2 | pergunta | pergunta | pergunta | nada
mantido | vazio | - | pergunta | vai | pergunta | não há
force falhou | v1 | v1 | nada | nada | nada | nada
force falhou | v1 | v2 | nada | nada | nada | nada
force falhou | v1 | - | só aqui | só aqui | só aqui | só aqui
force falhou | v2 | v2 | nada | nada | nada | nada
force falhou | meu | v1 | pergunta | pergunta | pergunta | pergunta
force falhou | meu | v2 | pergunta | pergunta | pergunta | pergunta
force falhou | meu | - | pergunta | pergunta | pergunta | pergunta
force falhou | - | v1 | nada | nada | nada | nada
force falhou | - | v2 | nada | nada | nada | nada
force falhou | - | - | nada | não há | nada | não há
force falhou | vazio | v1 | pergunta | pergunta | pergunta | nada
force falhou | vazio | v2 | pergunta | pergunta | pergunta | nada
force falhou | vazio | - | pergunta | pergunta | pergunta | não há
edit | v1 | v1 | nada | nada | nada | nada
edit | v1 | v2 | pergunta | pergunta | pergunta | pergunta
edit | v1 | - | só aqui | vai | vai | vai
edit | v2 | v2 | nada | nada | nada | nada
edit | meu | v1 | pergunta | pergunta | pergunta | pergunta
edit | meu | v2 | pergunta | pergunta | pergunta | pergunta
edit | meu | - | pergunta | vai | vai | vai
edit | - | v1 | nada | nada | nada | nada
edit | - | v2 | nada | nada | nada | nada
edit | - | - | nada | não há | nada | não há
edit | vazio | v1 | pergunta | pergunta | pergunta | nada
edit | vazio | v2 | pergunta | pergunta | pergunta | nada
edit | vazio | - | pergunta | vai | vai | não há`

// way é uma célula.
type way struct{ last, here, there, want string }

// Sem terminal, nenhuma célula troca nem tira um valor que esta máquina não aplicou.
func TestCapturaTabela(t *testing.T) {
	for _, line := range strings.Split(captureTable, "\n") {
		cols := strings.Split(strings.ReplaceAll(line, "-", ""), " | ")
		for i, kind := range []string{kindEnv, kindFile, kindGlob, kindJSON} {
			row := way{cols[0], cols[1], cols[2], cols[3+i]}
			t.Run(strings.Join([]string{kind, row.last, "aqui " + row.here, "cofre " + row.there}, ","), func(t *testing.T) {
				row.check(t, kind)
			})
		}
	}
}

// check roda a célula sem terminal e, se ela pergunta, com um não e com um sim.
func (row way) check(t *testing.T, kind string) {
	start := func() cell {
		c := newCell(t, kind)
		c.last(row.last)
		c.there(row.there)
		c.here(row.here)
		return c
	}
	c := start()
	if got := c.capture(); got != row.want {
		t.Fatalf("sem terminal: %s, quer %s", got, row.want)
	}
	mine := strings.TrimSuffix(row.here, "vazio")
	if kind == kindEnv && row.here == "vazio" && row.last != "aplicado" {
		mine = row.there // o K que nunca foi daqui fica; quem sai é o Z
	}
	if row.want == "vai" && c.stored() != mine {
		t.Errorf("cofre = %q", c.stored())
	}
	if row.want != "pergunta" {
		return
	}
	if got := start().capture("n"); got != "pergunta" {
		t.Errorf("com um não: %s", got)
	}
	if c = start(); c.capture("s") != "vai" || c.stored() != mine {
		t.Errorf("com um sim, cofre = %q", c.stored())
	}
	if got := c.capture(); got != "nada" { // publicado, está aplicado
		t.Errorf("de novo: %s", got)
	}
}
