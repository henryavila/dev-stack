package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// secondFolder leva o captor a outra pasta do projeto, onde nada foi aplicado. A
// pessoa da lista já é conhecida, para a única pergunta ser a do destino.
func (c captor) secondFolder(t *testing.T) captor {
	t.Helper()
	putFile(t, c.dir+"/.env", fileText(t, c.dir+"/.env")+"Z=1\n")
	if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil {
		t.Fatal(err)
	}
	c.dir = c.ignoredProject(t, "outra", ".env\ncerts/\n")
	c.ref.Dir, c.ref.Items = c.dir, []domain.Resource{envItem(c.dir, c.repo)}
	return c
}

// Destino que nunca foi aplicado aqui: a chave que só ele tem entra sem pergunta, e
// a que só o cofre tem fica. A que o cofre já tem com outro valor só vai com o sim.
func TestCapturaNuncaAplicado(t *testing.T) {
	for name, c := range map[string]struct {
		here    string
		answers []string
		want    string // vazio: nada foi gravado
		says    string
	}{
		"só chave nova":        {here: "A=1\nC=3\n", want: "A=1\nC=3\nB=1\nZ=1\n"},
		"valor sem terminal":   {here: "A=" + valueSentinel + "\nC=3\n", says: "vault apply --force"},
		"valor e um não":       {here: "A=" + valueSentinel + "\nC=3\n", answers: []string{"n"}, says: "não foi trocado"},
		"valor e Enter":        {here: "A=" + valueSentinel + "\n", answers: []string{""}, says: "não foi trocado"},
		"valor e um sim":       {here: "A=9\nC=3\n", answers: []string{"s"}, want: "A=9\nC=3\nB=1\nZ=1\n"},
		"igual não é pergunta": {here: "A=1\nB=1\nZ=1\n", want: "A=1\nB=1\nZ=1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newCaptor(t, "A=1\nB=1\n").secondFolder(t)
			putFile(t, m.dir+"/.env", c.here)
			head := m.output(t, m.origin, "rev-parse", "main")
			_, err := m.capture(t, m.vault(testkit.NewPrompt(c.answers...)), true)
			if c.want != "" {
				if err != nil {
					t.Fatal(err)
				}
				if got := m.published(t); !sameLines(got, c.want) {
					t.Errorf("cofre = %q, quer %q", got, c.want)
				}
				return
			}
			fails(t, err, "A: o cofre já tem outro valor", c.says)
			if errors.Is(err, domain.ErrNeedsUser) != (len(c.answers) == 0) || strings.Contains(err.Error(), valueSentinel) {
				t.Errorf("erro = %v", err)
			}
			clone := m.clone(t)
			if m.output(t, m.origin, "rev-parse", "main") != head || m.output(t, clone, "rev-parse", "HEAD") != head ||
				m.output(t, clone, "status", "--porcelain") != "" {
				t.Error("gravou no cofre")
			}
			if fileText(t, m.dir+"/.env") != c.here {
				t.Error("mudou o destino")
			}
		})
	}
}

// sameLines compara sem a ordem das chaves.
func sameLines(a, b string) bool {
	as, bs := strings.Fields(a), strings.Fields(b)
	seen := map[string]int{}
	for _, l := range as {
		seen[l]++
	}
	for _, l := range bs {
		seen[l]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

// No glob a pergunta é por arquivo: o que foi aplicado aqui vai sem ela, e o que
// nunca foi, não.
func TestCapturaNuncaAplicadoGlob(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	c.ref.Items = []domain.Resource{c.item("fixture-a/pems", "glob", "certs/*.pem")}
	putFile(t, c.dir+"/certs/a.pem", "um")
	if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil {
		t.Fatal(err)
	}
	putFile(t, c.dir+"/certs/a.pem", "dois")
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), true); err != nil || diff != "certs/a.pem: mudou" {
		t.Fatalf("aplicado aqui: %q, %v", diff, err)
	}
	// O b chega do cofre, e aqui já há um igual, que ninguém aplicou.
	other := c
	other.vaultMachine = c.other()
	putFile(t, other.data+"/identity.txt", c.id.String()+"\n")
	other.dir = c.ignoredProject(t, "terceira", ".env\ncerts/\n")
	other.ref.Dir, other.ref.Items = other.dir, []domain.Resource{other.item("fixture-a/pems", "glob", "certs/*.pem")}
	putFile(t, other.dir+"/certs/a.pem", "dois")
	putFile(t, other.dir+"/certs/b.pem", "igual")
	if _, err := other.capture(t, other.vault(testkit.NewPrompt("s")), true); err != nil {
		t.Fatal(err)
	}
	putFile(t, c.dir+"/certs/b.pem", "igual")
	putFile(t, c.dir+"/certs/a.pem", "quatro")
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), true); err != nil || diff != "certs/a.pem: mudou" {
		t.Fatalf("o a aplicado, com o b por aplicar: %q, %v", diff, err)
	}
	if err := os.Remove(c.dir + "/certs/b.pem"); err != nil {
		t.Fatal(err)
	}
	c = c.secondFolder(t)
	c.ref.Items = []domain.Resource{c.item("fixture-a/pems", "glob", "certs/*.pem")}
	putFile(t, c.dir+"/certs/a.pem", "três")
	putFile(t, c.dir+"/certs/b.pem", "novo")
	_, err := c.capture(t, c.vault(testkit.NewPrompt()), true)
	fails(t, err, "certs/a.pem: o cofre já tem outro valor")
	if !errors.Is(err, domain.ErrNeedsUser) || strings.Contains(err.Error(), "b.pem") {
		t.Errorf("erro = %v", err)
	}
	if err := os.Remove(c.dir + "/certs/a.pem"); err != nil {
		t.Fatal(err)
	}
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), true); err != nil || diff != "certs/b.pem: nova" {
		t.Errorf("só o novo: %q, %v", diff, err)
	}
}

// Nem --commit --push passa sem o sim; no terminal, a pergunta vem depois da
// diferença e vale também com as flags.
func TestBinarioVaultNuncaAplicado(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	if err := os.Rename(d.dir+"/.devstack", d.root+"/config"); err != nil {
		t.Fatal(err)
	}
	d.dir = d.ignoredProject(t, "outra", ".env\n")
	if err := os.Rename(d.root+"/config", d.dir+"/.devstack"); err != nil {
		t.Fatal(err)
	}
	putFile(t, d.dir+"/.env", "A="+valueSentinel+"\n")
	head := d.output(t, d.origin, "rev-parse", "main")
	code, items := d.both(t, "vault", "capture", "--commit", "--push")
	if it := items["vault capture"]; code != 1 || it.State != "action" || !strings.Contains(it.Detail+it.Hint, "vault apply") {
		t.Errorf("sem terminal: %d %+v", code, items)
	}
	if d.output(t, d.origin, "rev-parse", "main") != head || d.output(t, d.clone(t), "status", "--porcelain") != "" {
		t.Error("gravou no cofre")
	}
	tty := d.start(t, "vault", "capture", "--commit", "--push")
	tty.answer(t, "Trocar no cofre pelo daqui?", "s")
	code = tty.end(t)
	d.clean(t, tty.out.String(), tty.all)
	if code != 0 || !strings.Contains(tty.out.String(), "A: mudou") || d.published(t) != "A="+valueSentinel+"\n" {
		t.Errorf("com o sim: %d %s", code, tty.out)
	}
}

// O nome do escopo é um nome, e não um padrão do git: o commit de "fix*" não leva o
// arquivo solto que casa com ele.
func TestCapturaEscopoComAsterisco(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	c.ref.Scope = "fix*"
	c.ref.Items[0].Spec["scope"] = "fix*"
	putFile(t, c.clone(t)+"/fixture-solto.age", "da pessoa")
	if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil {
		t.Fatal(err)
	}
	if got := c.output(t, c.origin, "show", "--name-only", "--format=", "main"); got != "fix*.age" {
		t.Errorf("commit = %q", got)
	}
}

// O valor de um commit que não foi enviado não conta como aplicado: a pessoa segue a
// mensagem do push recusado, move o clone, e o apply não troca a edição dela.
func TestApplyDepoisDeMoverOClone(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	apply := func() {
		t.Helper()
		v := c.vault(testkit.NewPrompt())
		if err := v.Refresh(t.Context(), c.repo); err != nil {
			t.Fatal(err)
		}
		if _, err := v.Apply(t.Context(), c.ref, "", false); err != nil {
			t.Fatal(err)
		}
	}
	putFile(t, c.dir+"/.env", "A=meu\n")
	if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.vault(testkit.NewPrompt()).Apply(t.Context(), c.ref, "", false); err != nil {
		t.Fatal(err)
	}
	c.publish(t, "A=1\nB=3\n")
	clone := c.clone(t)
	fails(t, c.vault(testkit.NewPrompt()).Publish(t.Context(), c.repo, "cofre", true), clone)
	if err := os.Rename(clone, clone+".fora"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		apply()
		if got := fileText(t, c.dir+"/.env"); got != "A=meu\n" {
			t.Errorf("destino = %q", got)
		}
	}
	// O registro de antes vale inteiro: a edição é daqui, e o B é de lá.
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), true); err != nil || diff != "A: mudou" || c.published(t) != "A=meu\nB=3\n" {
		t.Errorf("captura: %q, %v, %q", diff, err, c.published(t))
	}
}
