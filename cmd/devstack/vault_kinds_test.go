package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// item é um pedido do projeto do captor.
func (c captor) item(id, kind, path string, more ...string) domain.Resource {
	spec := map[string]string{"kind": kind, "path": path, "repo": c.repo, "scope": "fixture-a", "dir": c.dir}
	for i := 0; i+1 < len(more); i += 2 {
		spec[more[i]] = more[i+1]
	}
	if spec["item"] != "" {
		delete(spec, "dir")
	}
	return domain.Resource{Kind: domain.KindVaultItem, ID: id, Spec: spec}
}

// O repositório vazio é o cofre que vai nascer: sem a lista de pessoas, para e diz o
// que criar; com ela, a primeira captura cria o ramo com os dois arquivos. Um push
// que falhou ali não perde o commit nem trava sem saída.
func TestCapturaPrimeiroCofre(t *testing.T) {
	m := newVaultMachine(t)
	m.gitUser(t)
	m.origin = m.root + "/novo.git"
	m.repo = "file://" + m.origin
	m.git(t, m.root, "init", "-q", "--bare", m.origin)
	c := captor{vaultMachine: m, dir: m.ignoredProject(t, "p", ".env\n")}
	c.ref.Repo, c.ref.Scope, c.ref.Dir, c.ref.Project = m.repo, "fixture-a", c.dir, "fixture-a"
	c.ref.Items = []domain.Resource{envItem(c.dir, m.repo)}
	putFile(t, c.dir+"/.env", "A=1\n")
	for range 2 { // de novo: o clone sem commit não trava a segunda vez
		_, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true)
		fails(t, err, "recipients.toml", "identity show")
		if !errors.Is(err, domain.ErrNeedsUser) {
			t.Error(err)
		}
	}
	clone := c.clone(t)
	putFile(t, clone+"/recipients.toml", recipients(c.id))
	if err := os.Rename(c.origin, c.origin+".fora"); err != nil {
		t.Fatal(err)
	}
	v := c.vault(testkit.NewPrompt("s"))
	draft, diff, err := v.Capture(t.Context(), c.ref)
	if err != nil || diffLine(diff) != "A: nova" {
		t.Fatalf("%v, %v", diff, err)
	}
	if err := errors.Join(draft.Seal(t.Context()), draft.Discard()); err != nil {
		t.Fatal(err)
	}
	fails(t, v.Publish(t.Context(), c.repo, "cofre", true), "git push", clone)
	if err := os.Rename(c.origin+".fora", c.origin); err != nil {
		t.Fatal(err)
	}
	fails(t, v.Refresh(t.Context(), c.repo), "está vazio", "git push", clone) // o install também avisa
	_, err = c.capture(t, c.vault(testkit.NewPrompt()), true)
	fails(t, err, "git push", clone)
	if !errors.Is(err, domain.ErrNeedsUser) || strings.Contains(err.Error(), "apague") {
		t.Errorf("com o commit por enviar: %v", err)
	}
	c.git(t, clone, "push", "-q", "origin", "HEAD")
	if got := c.output(t, clone, "ls-files"); got != "fixture-a.age\nrecipients.toml" {
		t.Errorf("commit = %q", got)
	}
	if err := v.Refresh(t.Context(), c.repo); err != nil {
		t.Errorf("depois do push: %v", err)
	}
	if got := c.published(t); got != "A=1\n" {
		t.Errorf("cofre = %q", got)
	}
}

// Num caminho só, a primeira captura com --commit e --push cria o ramo.
func TestCapturaPrimeiroCofreDeUmaVez(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	c.origin = c.root + "/novo.git"
	c.repo = "file://" + c.origin
	c.data = c.root + "/data3/devstack"
	c.git(t, c.root, "init", "-q", "--bare", c.origin)
	c.ref.Repo, c.ref.Items = c.repo, []domain.Resource{envItem(c.dir, c.repo)}
	putFile(t, c.data+"/identity.txt", c.id.String()+"\n")
	c.mustRefresh(t)
	putFile(t, c.clone(t)+"/recipients.toml", recipients(c.id))
	for _, env := range []string{"A=1\n", "A=2\n"} {
		putFile(t, c.dir+"/.env", env)
		if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil {
			t.Fatal(err)
		}
		if got := c.published(t); got != env {
			t.Errorf("cofre = %q", got)
		}
	}
}

// Os outros tipos: o json leva só a key, o glob entra e sai arquivo por arquivo, e o
// item que o projeto não declara continua no cofre.
func TestCapturaOutrosTipos(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	env := c.ref.Items
	putFile(t, c.home+"/.conta.json", `{"antes": 1, "conta": {"token": "x"}, "outra": "`+valueSentinel+`"}`)
	putFile(t, c.dir+"/certs/a.pem", "um")
	putFile(t, c.dir+"/certs/b.pem", "dois\x00")
	putFile(t, c.dir+"/certs/nota.txt", "fora")
	putFile(t, c.dir+"/certs/chave", "três")
	c.ref.Items = []domain.Resource{
		c.item("~/.conta.json#conta", "json", "~/.conta.json", "key", "conta", "item", "conta"),
		c.item("fixture-a/pems", "glob", "certs/*.pem"), c.item("fixture-a/chave", "file", "certs/chave"),
	}
	want := "conta: nova, certs/a.pem: nova, certs/b.pem: nova, certs/chave: nova"
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil || diff != want {
		t.Fatalf("diferença = %q, %v", diff, err)
	}
	if got := c.published(t); got != "A=1\n" {
		t.Errorf("o item não declarado mudou: %q", got)
	}
	if err := errors.Join(os.Remove(c.dir+"/certs/a.pem"), os.Remove(c.dir+"/certs/chave")); err != nil {
		t.Fatal(err)
	}
	putFile(t, c.dir+"/certs/c.pem", "novo")
	putFile(t, c.home+"/.conta.json", `{"conta": {"token": "y"}}`)
	want = "conta: mudou, certs/a.pem: saiu, certs/c.pem: nova"
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil || diff != want {
		t.Fatalf("diferença = %q, quer %q; %v", diff, want, err)
	}
	// Outra máquina recebe o que ficou.
	other := c.other()
	other.home = c.root + "/home2"
	if err := errors.Join(os.RemoveAll(other.data), os.RemoveAll(c.dir+"/certs"), os.Mkdir(other.home, 0o700)); err != nil {
		t.Fatal(err)
	}
	other.mustRefresh(t)
	for _, r := range append(c.ref.Items, env...) {
		if err := other.apply(t, r); err != nil {
			t.Fatal(err)
		}
	}
	if got := fileText(t, other.home+"/.conta.json"); !strings.Contains(got, `"y"`) || strings.Contains(got, "outra") {
		t.Errorf("json = %s", got)
	}
	found, _ := filepath.Glob(c.dir + "/certs/*")
	if len(found) != 3 || fileText(t, c.dir+"/certs/b.pem") != "dois\x00" || fileText(t, c.dir+"/certs/chave") != "três" {
		t.Errorf("certs = %q", found)
	}
}

// O --force no glob copia só os editados, cada um com o nome dele.
func TestForcaCopiaGlob(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	putFile(t, c.dir+"/certs/a.pem", "um")
	putFile(t, c.dir+"/certs/b.pem", "dois")
	c.ref.Items = []domain.Resource{c.item("fixture-a/pems", "glob", "certs/*.pem")}
	if _, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"mexido", "de novo"} { // no mesmo segundo, talvez
		putFile(t, c.dir+"/certs/a.pem", text)
		diff, err := c.vault(testkit.NewPrompt()).Apply(t.Context(), c.ref, "pems", true)
		if err != nil || diffLine(diff) != "certs/a.pem: mudou" || fileText(t, c.dir+"/certs/a.pem") != "um" {
			t.Fatalf("%v, %v", diff, err)
		}
	}
	found, _ := filepath.Glob(c.data + "/vault/backup/*/*")
	if len(found) != 2 || fileText(t, found[0])+fileText(t, found[1]) != "mexidode novo" {
		t.Errorf("cópias = %q", found)
	}
}

// O destino que a captura não lê: link, e o que o git não ignora.
func TestCapturaRecusaDestino(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	putFile(t, c.root+"/alvo", "A="+valueSentinel+"\n")
	if err := errors.Join(os.Remove(c.dir+"/.env"), os.Symlink(c.root+"/alvo", c.dir+"/.env")); err != nil {
		t.Fatal(err)
	}
	_, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true)
	fails(t, err, "é um link")
	if err := os.Remove(c.dir + "/.env"); err != nil {
		t.Fatal(err)
	}
	putFile(t, c.dir+"/.env", "A=2\n")
	putFile(t, c.dir+"/.gitignore", "")
	_, err = c.capture(t, c.vault(testkit.NewPrompt("s")), true)
	fails(t, err, ".gitignore")
	c.ref.Items = append(c.ref.Items, c.item("fixture-a/novo", "file", "certs/novo"))
	putFile(t, c.dir+"/.gitignore", ".env\ncerts/\n")
	_, err = c.capture(t, c.vault(testkit.NewPrompt("s")), true)
	fails(t, err, "novo", "não está no cofre nem no destino")
}

// O clone mudado durante a edição não é pisado.
func TestCapturaCloneMudou(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	putFile(t, c.dir+"/.env", "A=2\n")
	draft, _, err := c.vault(testkit.NewPrompt("s")).Capture(t.Context(), c.ref)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, c.clone(t)+"/fixture-a.age", "outro")
	fails(t, errors.Join(draft.Seal(t.Context()), draft.Discard()), "mudou durante a edição")
	if fileText(t, c.clone(t)+"/fixture-a.age") != "outro" {
		t.Error("gravou por cima")
	}
}

// A identidade estragada é dita pelo nome dela, e não leva ninguém a apagar o clone,
// que pode ter commit sem envio; a pasta que não é clone sai do lugar, e não do disco.
func TestCofreIdentidadeEstragada(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	id := c.data + "/identity.txt"
	putFile(t, id, valueSentinel)
	if err := os.Remove(c.dir + "/.env"); err != nil {
		t.Fatal(err)
	}
	_, err := c.vault(testkit.NewPrompt()).Apply(t.Context(), c.ref, "", false)
	fails(t, err, id, "identity import")
	if strings.Contains(err.Error(), c.clone(t)) || strings.Contains(err.Error(), valueSentinel) {
		t.Errorf("erro = %v", err)
	}
	clone := c.clone(t)
	if err := os.RemoveAll(clone + "/.git"); err != nil {
		t.Fatal(err)
	}
	err = c.refresh()
	fails(t, err, clone, "mova-a")
	if strings.Contains(err.Error(), "apague") {
		t.Errorf("erro = %v", err)
	}
}
