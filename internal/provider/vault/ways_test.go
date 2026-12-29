package vault

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

// git é o do clone: limpo, com quem faz o commit e nada por enviar.
func (b *box) git(c host.Call) host.Result {
	if b.fake != nil {
		return b.fake(c.Argv)
	}
	out := ""
	switch {
	case slices.Contains(c.Argv, "for-each-ref"), slices.Contains(c.Argv, "rev-list") && !slices.Contains(c.Argv, "--count"):
		out = "ramo"
	case slices.Contains(c.Argv, "--get-regexp"):
		out = "branch.main.merge refs/heads/main\n"
	case slices.Contains(c.Argv, "config"):
		out = "x"
	case slices.Contains(c.Argv, "rev-list"):
		out = "0"
	case slices.Contains(c.Argv, "cat-file"):
		out = b.theirs
	case slices.Contains(c.Argv, "hash-object"):
		out = b.hash(c.Argv)
	case slices.Contains(c.Argv, "ls-tree") && b.ahead:
		out = change(b.theirs)
	case slices.Contains(c.Argv, "ls-tree"), slices.Contains(c.Argv, "ls-files"),
		slices.Contains(c.Argv, "log") && slices.Contains(c.Argv, "HEAD") && b.ahead:
		out = change(b.text(b.clone() + "/fixture-a.age"))
	case slices.Contains(c.Argv, "log") && !slices.Contains(c.Argv, "--full-history"):
		for _, blob := range b.sent {
			out += ": " + blob + " M\tfixture-a.age\n"
		}
	}
	return host.Result{Stdout: []byte(out)}
}

// blob é o nome, no git, do <escopo>.age do clone.
func (b *box) blob() string { return blobOf(b.text(b.clone() + "/fixture-a.age")) }

func blobOf(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// change serve de linha do ls-tree, do ls-files e do log --raw.
func change(text string) string { return ": " + blobOf(text) + " M\tfixture-a.age\n" }

// hash é o git hash-object do arquivo que argv traz no fim.
func (b *box) hash(argv []string) string {
	name := argv[len(argv)-1]
	if !strings.HasPrefix(name, "/") {
		name = b.clone() + "/" + name
	}
	return blobOf(b.text(name))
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

// captureTable é a tabela do ADR 0031, item 7: a última aplicação, o destino, o cofre e
// o resultado em env-file, file, glob e json.
const captureTable = `aplicado | v1 | v1 | nada | nada | nada | nada
aplicado | v1 | v2 | atrasado | atrasado | atrasado | atrasado
aplicado | v1 | - | só aqui | só aqui | só aqui | só aqui
aplicado | v2 | v2 | nada | nada | nada | nada
aplicado | meu | v1 | vai | vai | vai | vai
aplicado | meu | v2 | conflito | conflito | conflito | conflito
aplicado | meu | - | pergunta | pergunta | pergunta | pergunta
aplicado | - | v1 | vai | atrasado | vai | atrasado
aplicado | - | v2 | conflito | atrasado | atrasado | atrasado
aplicado | - | - | nada | não há | nada | não há
aplicado | vazio | v1 | pergunta | pergunta | pergunta | atrasado
aplicado | vazio | v2 | conflito | conflito | conflito | atrasado
aplicado | vazio | - | pergunta | pergunta | pergunta | não há
nunca | v1 | v1 | nada | nada | nada | nada
nunca | v1 | v2 | pergunta | pergunta | pergunta | pergunta
nunca | v1 | - | vai | vai | vai | vai
nunca | v2 | v2 | nada | nada | nada | nada
nunca | meu | v1 | pergunta | pergunta | pergunta | pergunta
nunca | meu | v2 | pergunta | pergunta | pergunta | pergunta
nunca | meu | - | vai | vai | vai | vai
nunca | - | v1 | atrasado | atrasado | atrasado | atrasado
nunca | - | v2 | atrasado | atrasado | atrasado | atrasado
nunca | - | - | nada | não há | nada | não há
nunca | vazio | v1 | atrasado | pergunta | pergunta | atrasado
nunca | vazio | v2 | atrasado | pergunta | pergunta | atrasado
nunca | vazio | - | atrasado | vai | vai | não há
mantido | v1 | v1 | nada | nada | nada | nada
mantido | v1 | v2 | pergunta | pergunta | pergunta | pergunta
mantido | v1 | - | só aqui | só aqui | só aqui | só aqui
mantido | v2 | v2 | nada | nada | nada | nada
mantido | meu | v1 | pergunta | pergunta | pergunta | pergunta
mantido | meu | v2 | pergunta | pergunta | pergunta | pergunta
mantido | meu | - | pergunta | pergunta | pergunta | pergunta
mantido | - | v1 | atrasado | atrasado | atrasado | atrasado
mantido | - | v2 | atrasado | atrasado | atrasado | atrasado
mantido | - | - | nada | não há | nada | não há
mantido | vazio | v1 | pergunta | pergunta | pergunta | atrasado
mantido | vazio | v2 | pergunta | pergunta | pergunta | atrasado
mantido | vazio | - | pergunta | pergunta | pergunta | não há
force falhou | v1 | v1 | nada | nada | nada | nada
force falhou | v1 | v2 | atrasado | atrasado | atrasado | atrasado
force falhou | v1 | - | só aqui | só aqui | só aqui | só aqui
force falhou | v2 | v2 | nada | nada | nada | nada
force falhou | meu | v1 | pergunta | pergunta | pergunta | pergunta
force falhou | meu | v2 | pergunta | pergunta | pergunta | pergunta
force falhou | meu | - | pergunta | pergunta | pergunta | pergunta
force falhou | - | v1 | atrasado | atrasado | atrasado | atrasado
force falhou | - | v2 | atrasado | atrasado | atrasado | atrasado
force falhou | - | - | nada | não há | nada | não há
force falhou | vazio | v1 | atrasado | pergunta | pergunta | atrasado
force falhou | vazio | v2 | atrasado | pergunta | pergunta | atrasado
force falhou | vazio | - | atrasado | pergunta | pergunta | não há
edit | v1 | v1 | nada | nada | nada | nada
edit | v1 | v2 | pergunta | pergunta | pergunta | pergunta
edit | v1 | - | só aqui | só aqui | só aqui | só aqui
edit | v2 | v2 | nada | nada | nada | nada
edit | meu | v1 | pergunta | pergunta | pergunta | pergunta
edit | meu | v2 | pergunta | pergunta | pergunta | pergunta
edit | meu | - | pergunta | pergunta | pergunta | pergunta
edit | - | v1 | atrasado | atrasado | atrasado | atrasado
edit | - | v2 | atrasado | atrasado | atrasado | atrasado
edit | - | - | nada | não há | nada | não há
edit | vazio | v1 | pergunta | pergunta | pergunta | atrasado
edit | vazio | v2 | pergunta | pergunta | pergunta | atrasado
edit | vazio | - | pergunta | pergunta | pergunta | não há
não enviado | v1 | v1 | nada | nada | nada | nada
não enviado | v1 | v2 | pergunta | pergunta | pergunta | pergunta
não enviado | v1 | - | vai | vai | vai | vai
não enviado | v2 | v2 | nada | nada | nada | nada
não enviado | meu | v1 | pergunta | pergunta | pergunta | pergunta
não enviado | meu | v2 | pergunta | pergunta | pergunta | pergunta
não enviado | meu | - | vai | vai | vai | vai
não enviado | - | v1 | atrasado | atrasado | atrasado | atrasado
não enviado | - | v2 | atrasado | atrasado | atrasado | atrasado
não enviado | - | - | nada | não há | nada | não há
não enviado | vazio | v1 | pergunta | pergunta | pergunta | atrasado
não enviado | vazio | v2 | pergunta | pergunta | pergunta | atrasado
não enviado | vazio | - | pergunta | vai | vai | não há
enviado à mão | v1 | v1 | nada | nada | nada | nada
enviado à mão | v1 | v2 | atrasado | atrasado | atrasado | atrasado
enviado à mão | v1 | - | só aqui | só aqui | só aqui | só aqui
enviado à mão | v2 | v2 | nada | nada | nada | nada
enviado à mão | meu | v1 | vai | vai | vai | vai
enviado à mão | meu | v2 | conflito | conflito | conflito | conflito
enviado à mão | meu | - | pergunta | pergunta | pergunta | pergunta
enviado à mão | - | v1 | vai | atrasado | vai | atrasado
enviado à mão | - | v2 | conflito | atrasado | atrasado | atrasado
enviado à mão | - | - | nada | não há | nada | não há
enviado à mão | vazio | v1 | pergunta | pergunta | pergunta | atrasado
enviado à mão | vazio | v2 | conflito | conflito | conflito | atrasado
enviado à mão | vazio | - | pergunta | pergunta | pergunta | não há
reposição falhou | v1 | v1 | nada | nada | nada | nada
reposição falhou | v1 | v2 | atrasado | atrasado | atrasado | atrasado
reposição falhou | v1 | - | só aqui | só aqui | só aqui | só aqui
reposição falhou | v2 | v2 | nada | nada | nada | nada
reposição falhou | meu | v1 | vai | vai | vai | vai
reposição falhou | meu | v2 | conflito | conflito | conflito | conflito
reposição falhou | meu | - | pergunta | pergunta | pergunta | pergunta
reposição falhou | - | v1 | atrasado | atrasado | atrasado | atrasado
reposição falhou | - | v2 | atrasado | atrasado | atrasado | atrasado
reposição falhou | - | - | nada | não há | nada | não há
reposição falhou | vazio | v1 | atrasado | pergunta | pergunta | atrasado
reposição falhou | vazio | v2 | atrasado | conflito | conflito | atrasado
reposição falhou | vazio | - | atrasado | pergunta | pergunta | não há
gravou e caiu | v1 | v1 | nada | nada | nada | nada
gravou e caiu | v1 | v2 | atrasado | atrasado | atrasado | atrasado
gravou e caiu | v1 | v0 | atrasado | atrasado | atrasado | atrasado
gravou e caiu | v1 | - | só aqui | só aqui | só aqui | só aqui
gravou e caiu | v2 | v2 | nada | nada | nada | nada
gravou e caiu | meu | v1 | pergunta | pergunta | pergunta | pergunta
gravou e caiu | meu | v2 | pergunta | pergunta | pergunta | pergunta
gravou e caiu | meu | v0 | pergunta | pergunta | pergunta | pergunta
gravou e caiu | meu | - | pergunta | pergunta | pergunta | pergunta
gravou e caiu | - | v1 | atrasado | atrasado | atrasado | atrasado
gravou e caiu | - | v2 | atrasado | atrasado | atrasado | atrasado
gravou e caiu | - | - | nada | não há | nada | não há
gravou e caiu | vazio | v1 | atrasado | pergunta | pergunta | atrasado
gravou e caiu | vazio | v2 | atrasado | pergunta | pergunta | atrasado
gravou e caiu | vazio | - | atrasado | pergunta | pergunta | não há
primeira caiu | v1 | v1 | nada | nada | nada | nada
primeira caiu | v1 | v2 | atrasado | atrasado | atrasado | atrasado
primeira caiu | v1 | - | só aqui | só aqui | só aqui | só aqui
primeira caiu | v2 | v2 | nada | nada | nada | nada
primeira caiu | meu | v1 | pergunta | pergunta | pergunta | pergunta
primeira caiu | meu | v2 | pergunta | pergunta | pergunta | pergunta
primeira caiu | meu | - | pergunta | pergunta | pergunta | pergunta
primeira caiu | - | v1 | atrasado | atrasado | atrasado | atrasado
primeira caiu | - | v2 | atrasado | atrasado | atrasado | atrasado
primeira caiu | - | - | nada | não há | nada | não há
primeira caiu | vazio | v1 | atrasado | pergunta | pergunta | atrasado
primeira caiu | vazio | v2 | atrasado | pergunta | pergunta | atrasado
primeira caiu | vazio | - | atrasado | pergunta | pergunta | não há`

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
	if kind == kindEnv && row.here == "vazio" && row.last != "aplicado" && row.last != "enviado à mão" {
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
	left := kind == kindEnv && row.here == "vazio"                         // o K que ficou no cofre
	if got := c.capture(); got != "nada" && (!left || got != "atrasado") { // publicado, está aplicado
		t.Errorf("de novo: %s", got)
	}
}
