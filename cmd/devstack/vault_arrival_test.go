package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const sealedFile = "fixture-a.age"

// steps roda os comandos do git, um por linha, em dir.
func (c target) steps(t *testing.T, dir string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		c.git(t, dir, strings.Fields(line)...)
	}
}

// stops é o git que para no conflito.
func (c target) stops(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=teste", "-c", "user.email=teste@example.com", "-C", dir}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + c.home}
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("git %v não parou: %s", args, out)
	}
}

// keeps captura com o commit e sem o envio.
func (c target) keeps(t *testing.T, want string) {
	t.Helper()
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), false); err != nil || diff != want {
		t.Fatalf("%s: diferença = %q, quer %q; %v", c.kind, diff, want, err)
	}
}

// applies é o devstack vault apply: o clone que não se atualiza ainda serve. O arquivo com
// as marcas de conflito, ou sem o item, não se aplica.
func (c target) applies(t *testing.T) {
	t.Helper()
	v := c.vault(testkit.NewPrompt())
	_ = v.Refresh(t.Context(), c.repo)
	if _, err := v.Apply(t.Context(), c.ref, "", false); err != nil &&
		!strings.Contains(err.Error(), "não tem o item") && !strings.Contains(err.Error(), "arquivo cortado") {
		t.Fatal(err)
	}
}

// says é o que a captura diz de K, sem gravar nada.
func (c target) says(t *testing.T, want string) {
	t.Helper()
	v := c.vault(testkit.NewPrompt())
	if err := v.Refresh(t.Context(), c.repo); err != nil {
		t.Fatal(err)
	}
	draft, diff, err := v.Capture(t.Context(), c.ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Discard(); err != nil {
		t.Fatal(err)
	}
	if got := diffLine(diff); got != want {
		t.Errorf("%s: a captura diz %q, quer %q", c.kind, got, want)
	}
}

// env confere o .env inteiro.
func (c target) env(t *testing.T, want string) {
	t.Helper()
	if got := fileText(t, c.dir+"/.env"); got != want {
		t.Errorf(".env = %q, quer %q", got, want)
	}
}

// retires é outra pessoa que põe no remoto o cofre de rev, que não tem K.
func (c target) retires(t *testing.T, rev string) {
	t.Helper()
	c.steps(t, c.work, "fetch -q origin", "checkout -q -B main origin/main", "checkout -q "+rev+" -- "+sealedFile,
		"commit -qm retira", "push -q origin HEAD:main")
}

// proposals são os jeitos de levar o commit a outro ramo do remoto e voltar ao principal.
func proposals() map[string]func(t *testing.T, c target) {
	return map[string]func(t *testing.T, c target){
		"sem ramo local": func(t *testing.T, c target) {
			t.Helper()
			c.steps(t, c.clone(t), "push -q origin HEAD:refs/heads/proposta", "reset -q --hard @{upstream}")
		},
		"com ramo local": func(t *testing.T, c target) {
			t.Helper()
			c.steps(t, c.clone(t), "checkout -q -b proposta", "push -q -u origin proposta")
			c.applies(t) // o acompanhamento daqui é o da proposta, e não o do cofre
			c.steps(t, c.clone(t), "checkout -q main", "reset -q --hard origin/main")
		},
	}
}

// Um commit que só chegou a um ramo de proposta não vale: a chave apagada não volta, e a
// nova continua nova. Quando a proposta entra, vale, também se outra pessoa já a trocou.
func TestPropostaNaoEChegada(t *testing.T) {
	for name, proposes := range proposals() {
		t.Run("apagada, "+name, func(t *testing.T) {
			t.Parallel()
			c := newTarget(t, "env-file")
			c.put(t, "1")
			c.sends(t, "K: nova")
			c.put(t, "")
			c.keeps(t, "K: saiu")
			proposes(t, c)
			c.applies(t)
			c.env(t, "A=1\n")
			c.sends(t, "K: saiu")
		})
		for how, enters := range map[string][]string{
			"não entra":        nil,
			"entra por merge":  {"merge -q --no-ff --no-edit origin/proposta"},
			"entra por rebase": {"checkout -q -B proposta origin/proposta", "rebase -q main", "checkout -q main", "merge -q --ff-only proposta"},
		} {
			for _, kind := range []string{"env-file", "file", "glob", "json"} {
				t.Run(kind+", "+name+", "+how, func(t *testing.T) {
					t.Parallel()
					c := newTarget(t, kind)
					c.put(t, "1")
					c.keeps(t, c.key+": nova")
					proposes(t, c)
					c.applies(t)
					c.says(t, c.key+": nova")
					if enters == nil {
						return
					}
					c.elsewhere(t)
					c.steps(t, c.work, "fetch -q origin")
					before := strings.TrimSpace(c.output(t, c.work, "rev-parse", "HEAD"))
					c.steps(t, c.work, append(enters, "push -q origin HEAD:main")...)
					c.retires(t, before)
					c.says(t, c.key+": "+provider.OnlyHere)
				})
			}
		}
	}
}

// Quem volta o clone a uma versão antiga não a enviou: a chave que ela não tem não volta.
func TestVersaoAntigaNaoEChegada(t *testing.T) {
	for name, commit := range map[string][]string{"solta": nil, "num commit": {"commit -qm antiga"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newTarget(t, "env-file")
			c.put(t, "1")
			c.sends(t, "K: nova")
			c.put(t, "")
			c.steps(t, c.clone(t), append([]string{"checkout -q HEAD~1 -- " + sealedFile}, commit...)...)
			c.applies(t)
			c.steps(t, c.clone(t), "reset -q --hard @{upstream}")
			c.applies(t)
			c.env(t, "A=1\n")
			c.sends(t, "K: saiu")
		})
	}
}

// O que o apply de uma versão antiga não repõe não foi a pessoa que tirou.
func TestVersaoAntigaNaoApaga(t *testing.T) {
	c := newTarget(t, "env-file")
	c.put(t, "1")
	c.sends(t, "K: nova")
	c.steps(t, c.clone(t), "checkout -q HEAD~1 -- "+sealedFile)
	if err := os.Remove(c.dir + "/.env"); err != nil {
		t.Fatal(err)
	}
	c.applies(t)
	c.env(t, "A=1\n")
	c.steps(t, c.clone(t), "reset -q --hard @{upstream}")
	c.says(t, "")
	c.applies(t)
	c.env(t, "A=1\nK=1\n")
}

// O que veio do remoto num commit que se separou dele, e saiu de lá, não volta ao cofre.
func TestCommitSeparadoNaoRessuscita(t *testing.T) {
	c := newTarget(t, "env-file")
	c.steps(t, c.work, "fetch -q origin", "checkout -q -B main origin/main")
	c.publish(t, "A=1\nK=1\n")
	putFile(t, c.dir+"/.env", "A=2\n")
	c.keeps(t, "A: mudou")
	c.publish(t, "A=1\n")
	c.applies(t)
	c.env(t, "A=2\nK=1\n")
	if err := os.Rename(c.clone(t), c.root+"/movido"); err != nil {
		t.Fatal(err)
	}
	c.says(t, "A: mudou, K: "+provider.OnlyHere)
}

// O commit que espera no meio de um rebase não se perdeu: enviado depois, vale, e o que
// outra pessoa retira não volta ao cofre.
func TestApplyNoMeioDoRebase(t *testing.T) {
	for _, first := range []string{"conflito", "ours"} { // o que o apply acha no clone
		for _, kind := range []string{"env-file", "file", "glob", "json"} {
			t.Run(kind+", "+first, func(t *testing.T) {
				t.Parallel()
				c := newTarget(t, kind)
				c.put(t, "1")
				c.keeps(t, c.key+": nova")
				c.retires(t, "origin/main~1") // o cofre mudou no remoto
				c.stops(t, c.clone(t), "pull", "-q", "--rebase")
				if first == "ours" { // num rebase, é o do remoto
					c.steps(t, c.clone(t), "checkout -q --ours -- "+sealedFile)
				}
				c.applies(t)
				c.steps(t, c.clone(t), "checkout -q --theirs -- "+sealedFile, "add "+sealedFile, "-c core.editor=true rebase --continue",
					"push -q origin HEAD:main")
				c.retires(t, "origin/main~1")
				want := c.key + ": " + provider.OnlyHere
				if kind == "glob" { // lá, o item saiu inteiro
					want = "certs/a.pem: " + provider.OnlyHere + ", " + want
				}
				c.says(t, want)
			})
		}
	}
}

// Quem recusa o commit e o faz à mão, como a mensagem ensina, enviou o que capturou.
func TestRecusaOCommitEEnviaAMao(t *testing.T) {
	for _, kind := range []string{"env-file", "file", "glob", "json"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			c := newTarget(t, kind)
			c.put(t, "1")
			v := c.vault(testkit.NewPrompt())
			draft, _, err := v.Capture(t.Context(), c.ref)
			if err != nil {
				t.Fatal(err)
			}
			if err := draft.Seal(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := draft.Discard(); err != nil {
				t.Fatal(err)
			}
			fails(t, v.Publish(t.Context(), c.repo, "", false), "há mudança sem commit")
			c.steps(t, c.clone(t), "add "+sealedFile, "commit -qm mão", "push -q")
			c.retires(t, "origin/main~1")
			c.says(t, c.key+": "+provider.OnlyHere)
		})
	}
}

// O commit que só o clone tem não chegou, por mais que o Refresh rode.
func TestSoNoCloneNaoEChegada(t *testing.T) {
	c := newTarget(t, "env-file")
	c.put(t, "1")
	c.sends(t, "K: nova")
	c.put(t, "")
	c.keeps(t, "K: saiu")
	c.applies(t)
	c.steps(t, c.clone(t), "reset -q --hard @{upstream}")
	c.applies(t)
	c.env(t, "A=1\n")
	c.sends(t, "K: saiu")
}

// O Refresh de um cofre não resolve a pendência de outro.
func TestRefreshDeOutroCofre(t *testing.T) {
	c := newTarget(t, "env-file")
	other, clone := c.root+"/outro.git", c.clone(t)
	c.git(t, c.root, "clone", "-q", "--bare", c.origin, other)
	c.put(t, "1")
	c.keeps(t, "K: nova")
	if err := c.vault(testkit.NewPrompt()).Refresh(t.Context(), "file://"+other); err != nil {
		t.Fatal(err)
	}
	c.steps(t, clone, "push -q")
	c.retires(t, "origin/main~1")
	c.says(t, "K: "+provider.OnlyHere)
}
