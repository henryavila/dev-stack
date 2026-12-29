package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/provider/vault"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// captor é uma máquina com git configurado, a lista de pessoas publicada e um
// projeto com o .env já aplicado.
type captor struct {
	vaultMachine
	dir string
	ref provider.VaultRef
}

const valueSentinel = "valor-sentinela-91c2"

func (m vaultMachine) gitUser(t *testing.T) {
	t.Helper()
	putFile(t, m.home+"/.gitconfig", "[user]\n\tname = Pessoa Exemplo\n\temail = pessoa@example.com\n[init]\n\tdefaultBranch = main\n")
}

func recipients(ids ...*age.HybridIdentity) string {
	text := "schema = 1\n"
	for i, id := range ids {
		text += fmt.Sprintf("[[recipient]]\nname = 'pessoa-%d'\nkey = '%s'\nrecovery = %v\n", i, id.Recipient(), i == 0)
	}
	return text
}

// people publica a lista de pessoas.
func (m vaultMachine) people(t *testing.T, ids ...*age.HybridIdentity) {
	t.Helper()
	m.git(t, m.work, "pull", "-q", "--ff-only", "origin", "main")
	putFile(t, m.work+"/recipients.toml", recipients(ids...))
	m.git(t, m.work, "add", "-A")
	m.git(t, m.work, "commit", "-qm", "pessoas")
	m.git(t, m.work, "push", "-q", "origin", "HEAD")
}

func newCaptor(t *testing.T, env string) captor {
	t.Helper()
	m := newVaultMachine(t)
	m.git(t, m.work, "branch", "-M", "main")
	m.git(t, m.work, "push", "-q", "origin", "main")
	m.git(t, m.origin, "symbolic-ref", "HEAD", "refs/heads/main")
	m.gitUser(t)
	m.people(t, m.id)
	m.publish(t, env)
	c := captor{vaultMachine: m}
	c.dir = m.ignoredProject(t, "p", ".env\ncerts/\n")
	c.project(t, "p", "schema = 1\n[project]\nid = \"fixture-a\"\n[vault]\nrepo = \""+m.repo+
		"\"\n[vault.items.env]\nkind = \"env-file\"\npath = \".env\"\n")
	c.ref = provider.VaultRef{Project: "fixture-a", Dir: c.dir, Repo: m.repo, Scope: "fixture-a",
		Items: []domain.Resource{envItem(c.dir, m.repo)}}
	m.mustRefresh(t)
	if err := m.apply(t, c.ref.Items[0]); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c captor) vault(p host.Prompt, editor ...string) provider.Vault {
	ports := c.ports()
	ports.Prompt, ports.Clock = p, real.NewClock()
	return vault.NewVault(ports, editor)
}

// diffLine é a diferença sem as chaves em que vale o do cofre, que não o mudam.
func diffLine(diff []provider.VaultDiff) string {
	var out []string
	for _, d := range diff {
		if d.Change != provider.Behind {
			out = append(out, d.Key+": "+d.Change)
		}
	}
	return strings.Join(out, ", ")
}

// capture faz o caminho inteiro, sem editor.
func (c captor) capture(t *testing.T, v provider.Vault, push bool) (string, error) {
	t.Helper()
	if err := v.Refresh(t.Context(), c.repo); err != nil {
		return "", err
	}
	draft, diff, err := v.Capture(t.Context(), c.ref)
	if err != nil {
		return "", err
	}
	defer func() {
		if err := errors.Join(draft.Discard(), draft.Discard()); err != nil {
			t.Error(err)
		}
		c.noDraft(t)
	}()
	if !slices.ContainsFunc(diff, func(d provider.VaultDiff) bool { return d.Change != provider.OnlyHere && d.Change != provider.Behind }) {
		return diffLine(diff), nil
	}
	if err := draft.Seal(t.Context()); err != nil {
		return diffLine(diff), err
	}
	return diffLine(diff), v.Publish(t.Context(), c.repo, "cofre", push)
}

func (c captor) noDraft(t *testing.T) {
	t.Helper()
	if left, err := os.ReadDir(c.data + "/tmp"); err == nil && len(left) != 0 {
		t.Errorf("sobrou rascunho: %v", left)
	}
}

// output é a saída de um git, para conferir.
func (m vaultMachine) output(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %q: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// published é o .env que o cofre publicado dá a uma máquina limpa.
func (c captor) published(t *testing.T) string {
	t.Helper()
	other := c.other()
	if err := os.RemoveAll(other.data); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(c.root, "limpa")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	c.ignoredProject(t, "limpa", ".env\n")
	other.mustRefresh(t)
	if err := other.apply(t, envItem(dir, c.repo)); err != nil {
		t.Fatal(err)
	}
	return fileText(t, dir+"/.env")
}

// O destino, o cofre e o que foi aplicado: só vai para o cofre o que a pessoa mudou
// aqui, e o que outra pessoa mudou lá não volta atrás.
func TestCapturaTresVias(t *testing.T) {
	const base = "A=1\nB=1\n"
	for name, c := range map[string]struct {
		remote, here, diff, want, refused string
	}{
		"nada mudou":        {here: base},
		"só aqui":           {here: "A=9\nB=1\n", diff: "A: mudou", want: "A=9\nB=1\n"},
		"nova com nota":     {here: "# nota\nA=1\nB=1\nC=3\n", diff: "C: nova", want: "# nota\nA=1\nB=1\nC=3\n"},
		"saiu":              {here: "A=1\n", diff: "B: saiu", want: "A=1\n"},
		"só lá":             {remote: "A=1\nB=2\nN=5\n", here: base},
		"os dois lados":     {remote: "A=1\nB=2\nN=5\n", here: "A=9\nB=1\n", diff: "A: mudou", want: "A=9\nB=2\nN=5\n"},
		"a mesma chave":     {remote: "A=2\nB=1\n", here: "A=" + valueSentinel + "\nB=1\n", refused: "A"},
		"o mesmo valor":     {remote: "A=9\nB=1\n", here: "A=9\nB=1\n"},
		"arquivo ausente":   {},
		"linha que não lê":  {here: "A = " + valueSentinel + "\n", refused: "linha 1"},
		"valor sem aplicar": {here: "A=1\nB=1\nRANDOM=a[$(" + valueSentinel + ")]\n", refused: "RANDOM"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newCaptor(t, base)
			if c.remote != "" {
				m.publish(t, c.remote)
			}
			if c.here == "" {
				if err := os.Remove(m.dir + "/.env"); err != nil {
					t.Fatal(err)
				}
			} else {
				putFile(t, m.dir+"/.env", c.here)
			}
			head := m.output(t, m.origin, "rev-parse", "main")
			diff, err := m.capture(t, m.vault(testkit.NewPrompt("s")), true)
			if c.refused != "" {
				fails(t, err, c.refused)
				if strings.Contains(fmt.Sprint(err), valueSentinel) {
					t.Errorf("o erro mostra o valor: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if diff != c.diff {
				t.Errorf("diferença = %q, quer %q", diff, c.diff)
			}
			if c.diff == "" {
				clone := m.clone(t)
				if m.output(t, m.origin, "rev-parse", "main") != head || m.output(t, clone, "rev-parse", "HEAD") != head ||
					m.output(t, clone, "status", "--porcelain") != "" {
					t.Error("gravou no cofre sem diferença")
				}
			} else if got := m.published(t); got != c.want {
				t.Errorf("cofre = %q, quer %q", got, c.want)
			}
			if c.here != "" && fileText(t, m.dir+"/.env") != c.here {
				t.Error("a captura mudou o destino")
			}
		})
	}
}

// Depois de enviado, o destino deixa de contar como editado, e o install seguinte o
// atualiza. Sem envio, continua editado: o cofre de outra pessoa pode vencer.
func TestCapturaRegistra(t *testing.T) {
	for _, push := range []bool{true, false} {
		c := newCaptor(t, "A=1\n")
		putFile(t, c.dir+"/.env", "A=2\n")
		if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), push); err != nil {
			t.Fatal(err)
		}
		st, err := c.observe(t, c.ref.Items[0])
		if err != nil || (st.Spec[domain.SpecNote] == "") != push {
			t.Errorf("push %v: %+v, %v", push, st, err)
		}
		// O commit sem envio para a captura seguinte.
		_, err = c.capture(t, c.vault(testkit.NewPrompt("s")), true)
		if push && err != nil || !push && !errors.Is(err, domain.ErrNeedsUser) {
			t.Errorf("push %v: %v", push, err)
		}
		if !push {
			fails(t, err, "git push", c.clone(t))
		}
	}
}

// O que a pessoa preparou no índice do clone fica preparado, e fora do commit.
func TestCapturaIndiceDaPessoa(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	clone := c.clone(t)
	putFile(t, clone+"/notas", "1")
	c.git(t, clone, "add", "notas")
	putFile(t, clone+"/solto", "1")
	putFile(t, c.dir+"/.env", "A=2\n")
	if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil {
		t.Fatal(err)
	}
	if got := c.output(t, c.origin, "show", "--name-only", "--format=%an <%ae>%n%B", "main"); got != "Pessoa Exemplo <pessoa@example.com>\ncofre\n\n\nfixture-a.age" {
		t.Errorf("commit = %q", got)
	}
	if got := c.output(t, clone, "status", "--porcelain"); got != "A  notas\n?? solto" {
		t.Errorf("status = %q", got)
	}
}

// O remoto que andou depois do Refresh: nada é sobrescrito lá, o commit fica aqui, e
// a captura seguinte para sem gravar, dizendo a pasta.
func TestCapturaRemotoAndou(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	putFile(t, c.dir+"/.env", "A=2\n")
	v := c.vault(testkit.NewPrompt("s"))
	if err := v.Refresh(t.Context(), c.repo); err != nil {
		t.Fatal(err)
	}
	draft, _, err := v.Capture(t.Context(), c.ref)
	if err != nil {
		t.Fatal(err)
	}
	c.publish(t, "A=3\n")
	theirs := c.output(t, c.origin, "rev-parse", "main")
	if err := errors.Join(draft.Seal(t.Context()), draft.Discard()); err != nil {
		t.Fatal(err)
	}
	clone := c.clone(t)
	fails(t, v.Publish(t.Context(), c.repo, "cofre", true), "o remoto andou", clone, "mova essa pasta", "vault apply", "vault capture")
	mine := c.output(t, clone, "rev-parse", "HEAD")
	if c.output(t, c.origin, "rev-parse", "main") != theirs || c.output(t, clone, "show", "--format=%s", "-s") != "cofre" {
		t.Error("o remoto mudou, ou o commit local sumiu")
	}
	_, err = c.capture(t, c.vault(testkit.NewPrompt("s")), true)
	if !errors.Is(err, domain.ErrNeedsUser) || c.output(t, clone, "rev-parse", "HEAD") != mine {
		t.Errorf("divergência: %v", err)
	}
	fails(t, err, clone)
	if fileText(t, c.dir+"/.env") != "A=2\n" {
		t.Error("o destino mudou")
	}
}

// Quem segue a instrução do push recusado não perde nem a edição daqui nem a de lá:
// o commit que ficou de fora deixa a dúvida, que sem terminal recusa e com o sim vai.
func TestCapturaRemotoAndouAteOFim(t *testing.T) {
	for theirs, want := range map[string]string{"A=1\nB=3\n": "A=2\nB=3\n", "A=3\nB=1\n": "A=2\nB=1\n"} {
		c := newCaptor(t, "A=1\nB=1\n")
		putFile(t, c.dir+"/.env", "A=2\nB=1\n")
		v := c.vault(testkit.NewPrompt("s"))
		draft, _, err := v.Capture(t.Context(), c.ref)
		if err != nil {
			t.Fatal(err)
		}
		c.publish(t, theirs)
		if err := errors.Join(draft.Seal(t.Context()), draft.Discard()); err != nil {
			t.Fatal(err)
		}
		fails(t, v.Publish(t.Context(), c.repo, "cofre", true), "mova essa pasta")
		clone, aside := c.clone(t), c.root+"/guardada"
		if err := os.Rename(clone, aside); err != nil {
			t.Fatal(err)
		}
		v = c.vault(testkit.NewPrompt("s"))
		c.mustRefresh(t)
		if _, err := v.Apply(t.Context(), c.ref, "", false); err != nil {
			t.Fatal(err)
		}
		if got := fileText(t, c.dir+"/.env"); !strings.Contains(got, "A=2\n") {
			t.Fatalf("o apply perdeu a edição: %q", got)
		}
		_, err = c.capture(t, c.vault(testkit.NewPrompt()), true)
		fails(t, err, "env: A: o cofre já tem outro valor", "--force --item env")
		if got := c.published(t); got != theirs {
			t.Errorf("sem terminal, cofre = %q", got)
		}
		if _, err := c.capture(t, v, true); err != nil {
			t.Fatal(err)
		}
		if got := c.published(t); got != want || !strings.Contains(fileText(t, c.dir+"/.env"), "A=2\n") {
			t.Errorf("cofre = %q, quer %q", got, want)
		}
		if c.output(t, aside, "show", "--format=%s", "-s") != "cofre" {
			t.Error("o commit guardado sumiu")
		}
	}
}

// Sem rede, o commit fica, e o erro não culpa o remoto.
func TestCapturaSemRemoto(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	putFile(t, c.dir+"/.env", "A=2\n")
	v := c.vault(testkit.NewPrompt("s"))
	draft, _, err := v.Capture(t.Context(), c.ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(draft.Seal(t.Context()), draft.Discard(), os.Rename(c.origin, c.origin+".fora")); err != nil {
		t.Fatal(err)
	}
	err = v.Publish(t.Context(), c.repo, "cofre", true)
	fails(t, err, "git push", c.clone(t))
	if strings.Contains(err.Error(), "andou") || strings.Contains(err.Error(), c.origin) {
		t.Errorf("erro = %v", err)
	}
}

// O que impede o commit é dito antes de gravar, com a saída, e nada é desfeito.
func TestCapturaParaAntes(t *testing.T) {
	for name, c := range map[string]struct {
		spoil func(c captor, clone string)
		says  string
	}{
		"sem user.email": {func(c captor, _ string) { putFile(t, c.home+"/.gitconfig", "[user]\n\tname = x\n") }, "git config --global user.email"},
		"morreu antes do commit": {func(_ captor, clone string) {
			putFile(t, clone+"/fixture-a.age", fileText(t, clone+"/fixture-a.age")+"\n")
		}, "git commit"},
		"lista mexida": {func(c captor, clone string) {
			putFile(t, clone+"/recipients.toml", recipients(c.id)+"\n")
			c.git(t, clone, "add", "recipients.toml")
		}, "recipients.toml"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newCaptor(t, "A=1\n")
			clone := m.clone(t)
			putFile(t, m.dir+"/.env", "A=2\n")
			c.spoil(m, clone)
			before := fileText(t, clone+"/fixture-a.age") + fileText(t, clone+"/recipients.toml") + m.output(t, clone, "status", "--porcelain")
			_, err := m.capture(t, m.vault(testkit.NewPrompt("s")), true)
			fails(t, err, c.says)
			if !errors.Is(err, domain.ErrNeedsUser) {
				t.Errorf("erro = %v", err)
			}
			if after := fileText(t, clone+"/fixture-a.age") + fileText(t, clone+"/recipients.toml") + m.output(t, clone, "status", "--porcelain"); after != before {
				t.Error("mexeu no clone")
			}
		})
	}
}
