package vault

import (
	"errors"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/testkit"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

// Morrer em cada gravação, e só então o cofre mudar a chave que nasceu na versão
// interrompida e uma antiga, e tirar uma terceira.
func TestQuedaENovaVersao(t *testing.T) {
	r, env := ask4(kindEnv, ".env"), project+"/.env"
	for dead := 1; ; dead++ {
		b := newBox(t)
		b.vault("item", kindEnv, ".env", "A=1\nC=1\n")
		b.ok(b.apply(r))
		b.vault("item", kindEnv, ".env", "A=1\nC=1\nB=1\n")
		b.n, b.dead = 0, dead
		err := b.apply(r)
		b.dead = 0
		b.vault("item", kindEnv, ".env", "A=2\nB=2\n")
		b.want(r, "rewrite")
		b.ok(b.apply(r))
		b.wantText(env, "A=2\nC=1\nB=2\n") // a que saiu do cofre fica
		b.want(r, "ok")
		if err == nil {
			if dead < 4 {
				t.Errorf("só %d gravações", dead-1)
			}
			return
		}
	}
}

// Com todos os conhecidos editados, o arquivo novo do cofre entra, uma vez só.
func TestGlobTodosEditados(t *testing.T) {
	b, r, certs := newBox(t), ask4(kindGlob, "certs/*.pem"), project+"/certs/"
	b.vault("item", kindGlob, "certs/a.pem", "a1")
	b.ok(b.apply(r))
	b.put(certs+"a.pem", "da pessoa")
	b.want(r, "ok, editado à mão: …")
	for _, version := range []string{"2", "3"} {
		b.vault("item", kindGlob, "certs/a.pem", "a"+version, "certs/"+version+".pem", version)
		b.want(r, "rewrite")
		for range 3 {
			if b.see(r) == "rewrite" {
				b.ok(b.apply(r))
			}
			b.want(r, "ok, editado à mão: certs/a.pem: mudou")
		}
		b.wantText(certs+version+".pem", version)
		b.wantText(certs+"a.pem", "da pessoa")
	}
}

// O que só o Apply tem de recusar é nota no Observe: um erro ali pararia o install
// de todos os projetos.
func TestObserveNaoPara(t *testing.T) {
	r, env := ask4(kindEnv, ".env"), project+"/.env"
	for name, c := range map[string]struct {
		spoil      func(b *box)
		note, fail string
	}{
		"git falhou": {func(b *box) { b.ignore = 128 }, "ok, git check-ignore em \"" + project + "\" saiu com código 128", ""},
		"link": {func(b *box) {
			b.ok(b.Remove(env))
			b.Symlink(home+"/.bashrc", env)
		}, "ok, nada foi gravado: \"" + env + "\" é um link…", "é um link"},
		"pasta": {func(b *box) {
			b.ok(errors.Join(b.Remove(env), b.MkdirAll(env, 0o755)))
		}, "ok, nada foi gravado: \"" + env + "\" não é um arquivo comum", "não é um arquivo comum"},
	} {
		for _, applied := range []bool{true, false} {
			t.Logf("%s, já aplicado: %v", name, applied)
			b := newBox(t)
			b.vault("item", kindEnv, ".env", "A=1\n")
			b.put(env, "A=1\n")
			if applied {
				b.ok(b.Remove(env))
				b.ok(b.apply(r))
			}
			c.spoil(b)
			b.want(r, c.note)
			if c.fail != "" {
				refused(t, b.apply(r), c.fail)
			}
			b.wantText(home+"/.bashrc", "<.bashrc ausente>")
		}
	}
	b := newBox(t)
	b.ignore = 128
	b.vault("item", kindEnv, ".env", "A=1\n")
	refused(t, b.apply(r), "código 128")
	b.put(project+"/a.pem", "1")
	var why vaultdisk.Refusal
	if _, err := vaultdisk.Walk(foldFS{b.FS}, project, "A.pem", false); !errors.As(err, &why) {
		t.Errorf("a outra caixa não vira nota: %v", err)
	}
}

// Um arquivo do glob que virou link segura o item inteiro, que o Apply recusaria.
func TestGlobComLink(t *testing.T) {
	b, r, certs := newBox(t), ask4(kindGlob, "certs/*.pem"), project+"/certs/"
	b.vault("item", kindGlob, "certs/a.pem", "a1", "certs/b.pem", "b1")
	b.ok(b.apply(r))
	b.ok(b.Remove(certs + "a.pem"))
	b.Symlink(home+"/.bashrc", certs+"a.pem")
	b.vault("item", kindGlob, "certs/a.pem", "a2", "certs/b.pem", "b2")
	b.put(certs+".devstack-77", sentinel)
	b.want(r, "ok, nada foi gravado: \""+certs+"a.pem\" é um link, e o cofre não grava através dele; sobrou o temporário "+
		certs+".devstack-77, que tem segredo: apague-o")
	refused(t, b.apply(r), "é um link")
	b.wantText(certs+".devstack-77", "<.devstack-77 ausente>")
	b.put(certs+".devstack-77", sentinel)
	b.ok(errors.Join(b.Remove(certs+"b.pem"), b.Remove(certs+"a.pem"), b.Remove(certs+".devstack-77")))
	b.ok(b.Remove(project + "/certs"))
	b.put(home+"/.devstack-77", "de outro")
	b.Symlink(home, project+"/certs") // a pasta de trás do link não é listada
	b.want(r, "ok, nada foi gravado: \""+project+"/certs\" é um link, e o cofre não grava através dele")
	b.ok(b.Remove(project + "/certs"))
	b.ok(b.MkdirAll(certs, 0o700))
	b.put(certs+"b.pem", "b1")
	b.wantText(certs+"b.pem", "b1")
}

// O temporário de um processo morto tem segredo: sai mesmo quando o destino não
// muda, e mesmo quando o Apply recusa.
func TestSobra(t *testing.T) {
	r, env, left := ask4(kindEnv, "sub/.env"), project+"/sub/.env", project+"/sub/.devstack-77"
	b := newBox(t)
	b.vault("item", kindEnv, "sub/.env", "A=1\n")
	b.ok(b.apply(r))
	b.put(left, sentinel)
	b.put(project+"/sub/.devstack-meu", "da pessoa")
	b.ok(b.FS.WriteFile(project+"/sub/.devstack-88", []byte("da pessoa"), 0o644))
	b.want(r, "rewrite")
	b.ok(b.apply(r))
	b.wantText(left, "<.devstack-77 ausente>")
	b.want(r, "ok")
	b.put(env, "A=meu\n")
	b.put(left, sentinel)
	b.want(r, "ok, editado à mão: A: mudou; sobrou o temporário "+left+", que tem segredo: apague-o")
	refused(t, b.apply(r), "editado à mão")
	b.wantText(left, "<.devstack-77 ausente>")
	b.wantText(project+"/sub/.devstack-meu", "da pessoa")
	b.wantText(project+"/sub/.devstack-88", "da pessoa")
	b.ok(b.Remove(env))
	b.put(left, sentinel)
	b.Symlink(home+"/.bashrc", env)
	b.want(r, "ok, nada foi gravado: \""+env+"\" é um link, e o cofre não grava através dele; sobrou o temporário "+left+", que tem segredo: apague-o")
	// Atrás de um link, nada é varrido.
	b = newBox(t)
	b.vault("item", kindEnv, "sub/.env", "A=1\n")
	b.put(home+"/.devstack-77", "de outro")
	b.Symlink(home, project+"/sub")
	refused(t, b.apply(r), "é um link")
	b.wantText(home+"/.devstack-77", "de outro")
}

// O <escopo>.age do repositório que não é arquivo comum não é lido.
func TestCofreQueNaoEArquivo(t *testing.T) {
	r := ask4(kindFile, "a")
	dir, _ := vaultgit.Dir(data, repo)
	for name, spoil := range map[string]func(b *box, age string){
		"link": func(b *box, age string) {
			b.ok(b.FS.WriteFile(home+"/outro.age", []byte(b.text(age)), 0o600))
			b.ok(b.Remove(age))
			b.Symlink(home+"/outro.age", age)
		},
		"pasta": func(b *box, age string) { b.ok(errors.Join(b.Remove(age), b.MkdirAll(age, 0o700))) },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			b.vault("item", kindFile, "a", "1")
			b.ok(b.apply(r))
			spoil(b, dir+"/fixture-a.age")
			b.want(r, "ok, \""+dir+"/fixture-a.age\" não é um arquivo comum…")
			refused(t, b.apply(r), "não é um arquivo comum")
		})
	}
}

// A troca de except muda o que é do cofre, mesmo com o cofre igual.
func TestTrocaDeExcept(t *testing.T) {
	b, r := newBox(t), ask4(kindEnv, ".env", "except", "")
	b.vault("item", kindEnv, ".env", "A=1\nB=1\n")
	b.ok(b.apply(r))
	b.want(r, "ok")
	r.Spec["except"] = "B"
	b.want(r, "rewrite")
	b.ok(b.apply(r))
	b.want(r, "ok")
}

// Um projeto dentro dos dados do devstack gravaria por cima deles.
func TestDestinoNosDados(t *testing.T) {
	b := newBox(t)
	for dir, dest := range map[string]string{
		data: "identity.txt", data + "/vault": "hmac.key", path.Dir(data): "devstack/identity.txt", strings.ToUpper(data): "x",
	} {
		r := ask4(kindFile, dest)
		r.Spec["dir"] = dir
		b.vault("item", kindFile, dest, "1")
		refused(t, b.apply(r), "pasta do git ou do devstack")
	}
	b.wantText(data+"/identity.txt", string(b.id.Reveal()))
}

// O FS de mentira guarda o modo pedido, sem o umask.
func TestModos(t *testing.T) {
	b, r := newBox(t), ask4(kindFile, "nova/funda/a")
	b.vault("item", kindFile, "nova/funda/a", "1")
	b.ok(b.apply(r))
	for name, want := range map[string]fs.FileMode{
		data + "/vault/hmac.key": 0o600, data + "/vault/applied.json": 0o600, project + "/nova/funda/a": 0o600,
		project + "/nova": 0o700 | fs.ModeDir, project + "/nova/funda": 0o700 | fs.ModeDir,
	} {
		if info, err := b.Lstat(name); err != nil || info.Mode() != want {
			t.Errorf("%s: %v, %v, quer %v", name, info, err, want)
		}
	}
	// Data/vault já existe por causa do clone; aqui, é o registro que a cria.
	fresh := testkit.NewFS()
	book, err := vaultdisk.Read(fresh, data+"/vault")
	b.ok(errors.Join(err, book.Save(fresh)))
	if info, err := fresh.Lstat(data + "/vault"); err != nil || info.Mode() != 0o700|fs.ModeDir {
		t.Errorf("Data/vault: %v, %v", info, err)
	}
}
