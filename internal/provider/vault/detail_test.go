package vault

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/testkit"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

// foldFS é o disco que não diferencia a caixa.
type foldFS struct{ *testkit.FS }

func (f foldFS) Lstat(name string) (fs.FileInfo, error) { return f.FS.Lstat(strings.ToLower(name)) }

func TestDetalhes(t *testing.T) {
	r, env := ask4(kindEnv, ".env"), project+"/.env"
	b := newBox(t)
	b.vault("item", kindEnv, ".env", "U=\"${A}\"\nX=\"$(id)\"\n")
	b.ok(b.apply(r))
	b.wantText(env, "U=\"${A}\"\nX='$(id)'\n")
	b.put(env, "U='${A}'\nX='$(id)'\n")
	b.want(r, "ok, editado à mão: U: mudou")
	b.put(env, "U=\"${A}\"\nX='$(id)'\n")
	b.want(r, "ok")
	b.ok(b.Remove(data + "/vault/hmac.key"))
	b.want(r, "ok") // sem a chave, compara com o cofre
	b.ok(b.Remove(env))
	b.ok(b.apply(r))
	b.want(r, "ok")
	b.put(data+"/vault/applied.json", "{")
	refused(t, b.apply(r), "ilegível")
	b.put(project+"/a.pem", "1")
	if _, err := walk(foldFS{b.FS}, project, "A.pem", false); err == nil {
		t.Error("aceitou o nome em outra caixa")
	}
}

// Os avisos dizem a chave ou o motivo, nunca o valor, e não pedem ação.
func TestAvisos(t *testing.T) {
	r := ask4(kindEnv, ".env")
	for name, c := range map[string]struct {
		text   string
		ignore int
		noGit  bool
		want   string
	}{
		"shell":     {"PATH=/" + sentinel + "\nA=1\n", 0, false, "ok, PATH vem do cofre e muda o próprio shell ou o Node"},
		"node":      {"A=\"" + sentinel + "' \\$x\"\nB=\"d'agua\"\n", 0, false, "ok, A: o dotenv do Node pode ler este valor com barras a mais"},
		"fora":      {"A=1\n", 128, true, "ok, o projeto está fora do git"},
		"rastreado": {"A=1\n", 1, false, "ok, o git não ignora .env, e o segredo iria para um commit: ponha-o no .gitignore"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			if c.noGit {
				b.ok(b.Remove(project + "/.git"))
				b.ignore = c.ignore
			}
			b.vault("item", kindEnv, ".env", c.text)
			b.ok(b.apply(r))
			b.ignore = c.ignore
			b.want(r, c.want)
		})
	}
	b := newBox(t)
	b.ignore = 128 // o git falhou, e não é porque o projeto está fora dele
	b.vault("item", kindEnv, ".env", "A=1\n")
	refused(t, b.apply(r), "código 128")
}

// O cofre que volta a uma versão já trocada é aplicado, com aviso.
func TestVersaoAntiga(t *testing.T) {
	b, r := newBox(t), ask4(kindFile, "a")
	dir, _ := vaultgit.Dir(data, repo)
	b.vault("item", kindFile, "a", "1")
	old := b.text(dir + "/fixture-a.age")
	b.ok(b.apply(r))
	b.vault("item", kindFile, "a", "2")
	b.ok(b.apply(r))
	b.want(r, "ok")
	b.put(dir+"/fixture-a.age", old)
	b.want(r, "rewrite")
	b.ok(b.apply(r))
	b.wantText(project+"/a", "1")
	b.want(r, "ok, o cofre voltou a uma versão antiga…")
	b.vault("item", kindFile, "a", "3")
	b.ok(b.apply(r))
	b.want(r, "ok")
}

// No glob, cada arquivo segue sozinho: o editado fica, o novo entra e o que saiu
// do cofre passa a ser da pessoa.
func TestGlob(t *testing.T) {
	b, r, certs := newBox(t), ask4(kindGlob, "certs/*.pem"), project+"/certs/"
	b.vault("item", kindGlob, "certs/a.pem", "a1", "certs/b.pem", "b1", "certs/c.pem", "c1")
	b.want(r, "create")
	b.ok(b.apply(r))
	b.put(certs+"a.pem", "da pessoa")
	b.put(certs+"d.pem", "da pessoa")
	b.want(r, "ok, editado à mão: certs/a.pem: mudou")
	b.vault("item", kindGlob, "certs/a.pem", "a2", "certs/b.pem", "b2", "certs/d.pem", "d2", "certs/e.pem", "e2")
	b.want(r, "rewrite")
	b.ok(b.apply(r))
	for name, want := range map[string]string{"a": "da pessoa", "b": "b2", "c": "c1", "d": "da pessoa", "e": "e2"} {
		b.wantText(certs+name+".pem", want)
	}
	b.want(r, "ok, editado à mão: certs/a.pem: mudou; editado à mão: certs/d.pem: mudou")
	b.ok(b.Remove(certs + "e.pem"))
	b.want(r, "rewrite")
	b.ok(b.Remove(data + "/identity.txt"))
	if err := b.apply(r); !errors.Is(err, domain.ErrNeedsUser) {
		t.Errorf("sem identidade: %v", err)
	}
}

func TestCompare(t *testing.T) {
	got := compare("i", map[string]string{"A": "1", "B": "1", "C": "1"}, map[string]string{"A": "1", "B": "2", "D": "1"})
	if text := diffText(got); text != "B: mudou, C: saiu, D: nova" || got[0].Item != "i" {
		t.Errorf("diferença = %+v", got)
	}
	if got := compare("i", nil, map[string]string{"A": "1"}); diffText(got) != "A: nova" {
		t.Errorf("sem nada antes = %+v", got)
	}
}
