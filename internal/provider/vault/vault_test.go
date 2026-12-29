package vault

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// As cinco linhas da tabela do ADR 0031, item 5.
func TestTabela(t *testing.T) {
	b, r, env := newBox(t), ask4(kindEnv, ".env", "except", "MAIL"), project+"/.env"
	b.vault("item", kindEnv, ".env", "A=1\nU=\"${A}\"\nMAIL=x\n")
	b.want(r, "create")
	b.ok(b.apply(r))
	b.wantText(env, "A=1\nU=\"${A}\"\nMAIL=x\n")
	b.want(r, "ok")
	b.put(env, "A=1\nU=\"${A}\"\nMAIL=meu\nEXTRA=1\n") // except e chave extra são da pessoa
	b.want(r, "ok")
	b.vault("item", kindEnv, ".env", "A=2\nU=\"${A}\"\nMAIL=y\nEXTRA="+sentinel+"\n")
	b.want(r, "rewrite")
	b.ok(b.apply(r))
	b.wantText(env, "A=2\nU=\"${A}\"\nMAIL=meu\nEXTRA=1\n") // a chave da pessoa não é trocada
	b.want(r, "ok, editado à mão: EXTRA: mudou")
	for _, edit := range []string{"A=9\nU=\"${A}\"\n", "A=2\nU='${A}'\n", "U=\"${A}\"\n", "A = quebrado\n"} {
		b.put(env, edit)
		b.want(r, "ok, editado à mão: …")
		if err := b.apply(r); err == nil {
			t.Errorf("gravou por cima de %q", edit)
		}
		b.wantText(env, edit)
	}
	fresh := newBox(t)
	fresh.vault("item", kindEnv, ".env", "A=1\n")
	fresh.put(env, "A='1'\n")
	fresh.want(r, "ok")
	fresh.put(env, "A="+sentinel+"\n")
	fresh.want(r, "ok, diferente do cofre, e nunca aplicado: A: mudou")
	refused(t, fresh.apply(r), "editado à mão")
	fresh.ok(fresh.Remove(data + "/identity.txt"))
	fresh.want(r, "ok, não comparado: falta a identidade")
	if err := fresh.apply(r); !errors.Is(err, domain.ErrNeedsUser) {
		t.Errorf("sem identidade: %v", err)
	}
}

// Morrer em cada mudança deixa cada destino inteiro, e a vez seguinte termina.
func TestQueda(t *testing.T) {
	glob, env := ask4(kindGlob, "certs/*.pem"), ask4(kindEnv, ".env")
	for name, c := range map[string]struct {
		r        domain.Resource
		old, new []string
	}{
		"env":  {env, []string{".env", "A=1\n"}, []string{".env", "A=2\nB=1\n"}},
		"glob": {glob, []string{"certs/a.pem", "a1", "certs/b.pem", "b1"}, []string{"certs/a.pem", "a2", "certs/b.pem", "b2"}},
	} {
		for _, first := range []bool{true, false} {
			for dead := 1; ; dead++ {
				b := newBox(t)
				if !first {
					b.vault("item", c.r.Spec["kind"], c.old...)
					b.ok(b.apply(c.r))
				}
				b.vault("item", c.r.Spec["kind"], c.new...)
				b.n, b.dead = 0, dead
				err := b.apply(c.r)
				b.dead = 0
				for i := 0; i < len(c.new); i += 2 {
					got := b.text(project + "/" + c.new[i])
					if got != c.new[i+1] && (first && !strings.Contains(got, "ausente") || !first && got != c.old[i+1]) {
						t.Fatalf("%s: morte %d deixou %q", name, dead, got)
					}
				}
				if err == nil {
					break
				}
				if s := b.see(c.r); s != "create" && s != "rewrite" {
					t.Fatalf("%s, primeira %v, morte %d: %q", name, first, dead, s)
				}
				b.again(c.r, c.new)
				b.ok(b.apply(c.r))
				b.want(c.r, "ok")
			}
		}
	}
}

// again morre de novo, em qualquer ponto, com uma terceira versão no cofre: nunca
// parece edição da pessoa.
func (b *box) again(r domain.Resource, text []string) {
	b.t.Helper()
	third := slices.Clone(text)
	third[1] += "C=3\n"
	b.vault("item", r.Spec["kind"], third...)
	for dead := 1; dead < 12; dead++ {
		b.n, b.dead = 0, dead
		_ = b.apply(r)
		b.dead = 0
		if s := b.see(r); s != "create" && s != "rewrite" && s != "ok" {
			b.t.Fatalf("morreu de novo na mudança %d: %q", dead, s)
		}
	}
}

// Quem edita entre a leitura e a gravação não perde nada, e o link posto ali não é
// atravessado.
func TestCorrida(t *testing.T) {
	r, env := ask4(kindFile, "sub/a.key"), project+"/sub/a.key"
	for name, spoil := range map[string]func(b *box){
		"edição": func(b *box) { b.put(env, "da pessoa") },
		"link": func(b *box) {
			b.ok(errors.Join(b.Remove(env), b.Remove(project+"/sub")))
			b.Symlink(home, project+"/sub")
		},
	} {
		b := newBox(t)
		b.vault("item", kindFile, "sub/a.key", "1")
		b.ok(b.apply(r))
		b.vault("item", kindFile, "sub/a.key", "2")
		b.before = func(changed string) {
			if strings.HasSuffix(changed, "applied.json") {
				b.before = func(string) {}
				spoil(b)
			}
		}
		if err := b.apply(r); err == nil {
			t.Errorf("%s: gravou", name)
		}
		if got := b.text(home + "/a.key"); got == "2" || b.text(env) == "2" {
			t.Errorf("%s: o segredo foi gravado", name)
		}
	}
}

// Nada sai do que o devstack.toml declara.
func TestHostil(t *testing.T) {
	for name, c := range map[string]struct {
		r    domain.Resource
		kind string
		file []string
		want string
	}{
		"outro path":  {ask4(kindFile, "a"), kindFile, []string{"b", sentinel}, "que não é o"},
		"outro kind":  {ask4(kindFile, "a"), kindEnv, []string{"a", "A=" + sentinel}, "no cofre e file"},
		"bashrc":      {ask4(kindJSON, "~/.a.json", "key", "k"), kindJSON, []string{"~/.bashrc", "1"}, "que não é o"},
		"outra pasta": {ask4(kindGlob, "c/*"), kindGlob, []string{"c/d/x", "1"}, "que não é o"},
		"oculto":      {ask4(kindGlob, "c/*"), kindGlob, []string{"c/.envrc", "1"}, "que não é o"},
		"caixa":       {ask4(kindGlob, "c/*"), kindGlob, []string{"c/x", "1", "c/X", "2"}, "duas caixas"},
		"git":         {ask4(kindFile, ".GIT/hooks/x"), kindFile, []string{".GIT/hooks/x", "1"}, "pasta do git"},
		"sai":         {ask4(kindFile, "../x"), kindFile, []string{"x", "1"}, "relativo e limpo"},
		"devstack":    {ask4(kindJSON, "~/.config/devstack/p.json", "key", "k"), kindJSON, []string{"~/x", "1"}, "do devstack"},
		"projeto":     {ask4(kindJSON, "~/outro/p.json", "key", "k"), kindJSON, []string{"~/outro/p.json", "1"}, "dentro de um projeto"},
		"json":        {ask4(kindJSON, "~/p.json", "key", "k"), kindJSON, []string{"~/p.json", sentinel}, "não é JSON"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			b.ok(b.MkdirAll(home+"/outro/.devstack", 0o755))
			b.vault("item", c.kind, c.file...)
			refused(t, b.apply(c.r), c.want)
			if entries, _ := b.ReadDir(project); len(entries) != 1 {
				t.Errorf("gravou no projeto: %v", entries)
			}
		})
	}
	b := newBox(t)
	b.ignore = 1
	b.vault("item", kindFile, "a", "1")
	refused(t, b.apply(ask4(kindFile, "a")), ".gitignore")
	b.wantText(project+"/a", "<a ausente>")
	b.Symlink(home+"/.bashrc", project+"/a")
	refused(t, b.apply(ask4(kindFile, "a")), "é um link")
	b.put(data+"/vault/applied.json", "{")
	if _, err := NewObserver(host.ReadPorts{FS: b, Exec: b, Data: data, Home: home}).Observe(t.Context(), ask4(kindFile, "a")); err == nil {
		t.Error("applied.json ilegível não é erro")
	}
}

// O json só muda a key, e o temporário de um processo morto sai.
func TestJSON(t *testing.T) {
	b, r := newBox(t), ask4(kindJSON, "~/a.json", "key", "k")
	b.vault("item", kindJSON, "~/a.json", `{"t":1}`)
	b.put(home+"/a.json", `{"x":1.0}`)
	b.put(home+"/.devstack-123", sentinel)
	b.want(r, "create")
	b.ok(b.apply(r))
	b.want(r, "ok")
	b.wantText(home+"/a.json", "{\n  \"x\": 1.0,\n  \"k\": {\n    \"t\": 1\n  }\n}")
	b.wantText(home+"/.devstack-123", "<.devstack-123 ausente>")
	info, err := b.Stat(home + "/a.json")
	if err != nil || info.Mode() != 0o600 {
		t.Errorf("modo %v, %v", info.Mode(), err)
	}
	if got := b.text(data + "/vault/applied.json"); !slices.Contains(strings.Split(got, `"`), "marks") || strings.Contains(got, sentinel) {
		t.Errorf("applied.json = %q", got)
	}
}
