package vault

import (
	"errors"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/seal"
)

// edited abre o edit do glob pattern, cujo cofre tem certs/k.pem e, noutro item,
// certs/de-outro.pem; do é o editor, com a pasta do item. Quem pergunta ouve não.
func edited(t *testing.T, pattern string, do func(c cell, dir string) error) (string, error) {
	t.Helper()
	c := newCell(t, kindGlob)
	c.r = ask4(kindGlob, pattern)
	file := func(name string) []seal.File {
		return []seal.File{{Path: "certs/" + name, Mode: 0o600, Data: domain.NewSecret([]byte("1"))}}
	}
	first := "k.pem"
	if strings.HasSuffix(pattern, "~") {
		first = "k~"
	}
	sealed, err := seal.Encrypt("fixture-a", []seal.Item{
		{ID: "item", Kind: kindGlob, Files: file(first)}, {ID: "outro", Kind: kindGlob, Files: file("de-outro.pem")},
	}, c.to)
	c.ok(err)
	c.put(c.clone()+"/fixture-a.age", string(sealed))
	c.edit = func(call host.Call) error { return do(c, path.Dir(call.Argv[1])) }
	d, _ := c.begin(c.person("n"), "")
	diff, err := d.Edit(t.Context())
	return seen(diff), err
}

// O que é temporário de um editor não entra nem trava, também no glob que casa com tudo; no
// que pede esses nomes, é arquivo como os outros. Só o 4913 vazio é o teste do vim.
func TestRascunhoTemporario(t *testing.T) {
	names := func(pattern, text string, names ...string) (string, error) {
		return edited(t, pattern, func(c cell, dir string) error {
			var err error
			for _, name := range names {
				err = errors.Join(err, c.FS.WriteFile(dir+"/"+name, []byte(text), 0o600))
			}
			return err
		})
	}
	for _, c := range []struct{ pattern, text, name, want string }{
		{"certs/*", "x", "k.pem~", ""}, {"certs/*", "x", ".k.pem.swp", ""}, {"certs/*", "x", ".k.pem.swo", ""}, {"certs/*", "x", ".swp", ""},
		{"certs/*", "x", "#k.pem#", ""}, {"certs/*", "x", ".#k.pem", ""}, {"certs/*", "x", ".k.pem.kate-swp", ""}, {"certs/*", "", "4913", ""},
		{"certs/*", "x", "4913", "certs/4913: nova"}, {"certs/*", "x", "k.swp", "certs/k.swp: nova"}, {"certs/*", "x", "#k", "certs/#k: nova"},
		{"certs/*~", "x", "n~", "certs/n~: nova"}, {"certs/*.pem", "", "n.pem", "certs/n.pem: nova"},
	} {
		if got, err := names(c.pattern, c.text, c.name); err != nil || got != c.want {
			t.Errorf("%s em %s: %q, %v; quer %q", c.name, c.pattern, got, err, c.want)
		}
	}
	if _, err := names("certs/*.pem", "x", "b.txt", "a.txt"); err == nil || !strings.Contains(err.Error(), "a.txt") || !strings.Contains(err.Error(), "b.txt") {
		t.Errorf("não diz os dois nomes: %v", err)
	}
}

// As regras da captura valem para o arquivo novo: o caminho de outro item, o tamanho, e a
// pasta do glob que virou link não é seguida.
func TestRascunhoNovoRecusado(t *testing.T) {
	for want, do := range map[string]func(c cell, dir string) error{
		"no item \"outro\"": func(c cell, dir string) error { return c.FS.WriteFile(dir+"/de-outro.pem", []byte(sentinel), 0o600) },
		"passa de 8388608 bytes": func(c cell, dir string) error {
			return c.FS.WriteFile(dir+"/n.pem", slices.Repeat([]byte("x"), maxDraft+1), 0o600)
		},
		"/1-item\" está fora": func(c cell, dir string) error {
			c.put(home+"/n.pem", sentinel)
			err := errors.Join(c.FS.Remove(dir+"/k.pem"), c.FS.Remove(dir))
			c.Symlink(home, dir)
			return err
		},
	} {
		_, err := edited(t, "certs/*.pem", do)
		refused(t, err, want)
		refused(t, err, "o rascunho é apagado")
	}
}

// Num glob, só fica como permissão o que tem o conteúdo do cofre; o que falta é conteúdo.
func TestMotivoNoGlob(t *testing.T) {
	c := newCell(t, kindGlob)
	c.there("v1")
	c.ok(c.apply(c.r))
	c.ok(c.FS.WriteFile(c.dest(), []byte("v1"), 0o644))
	source := func() string {
		c.t.Helper()
		st, err := NewObserver(host.ReadPorts{FS: c, Exec: c, Data: data, Home: home}).Observe(t.Context(), c.r)
		c.ok(err)
		return st.Spec[attrSource] + ": " + st.Spec[domain.SpecNote]
	}
	const open = ": certs/k.pem tem o que o cofre tem, mas outros usuários podem ler: rode devstack vault apply ou chmod 600"
	if got := source(); got != opened+open {
		t.Errorf("%q", got)
	}
	c.ok(c.FS.Remove(project + "/certs/z.pem"))
	if got := source(); got != changed+open {
		t.Errorf("com outro ausente: %q", got)
	}
}

// Sem o cofre para comparar, ou com a chave que o registro ainda diz diferente dele, a nota
// só fala da permissão.
func TestMotivoSemAfirmarConteudo(t *testing.T) {
	const claims, open = "tem o que o cofre tem", ".env: outros usuários podem ler"
	for name, row := range map[string]struct {
		says string
		do   func(c cell)
	}{
		"sem o escopo no clone": {"o cofre não tem o escopo", func(c cell) {
			c.there("v1")
			c.ok(c.apply(c.r))
			c.ok(c.FS.Remove(c.clone() + "/fixture-a.age"))
		}},
		"chave mantida": {"K: o destino não acompanha o cofre", func(c cell) {
			c.last("mantido")
			c.here("v1") // a pessoa põe o valor do cofre à mão
		}},
	} {
		c := newCell(t, kindEnv)
		row.do(c)
		c.ok(c.FS.WriteFile(c.dest(), []byte(c.text(c.dest())), 0o644))
		st, err := NewObserver(host.ReadPorts{FS: c, Exec: c, Data: data, Home: home}).Observe(t.Context(), c.r)
		c.ok(err)
		note := st.Spec[domain.SpecNote]
		if st.Spec[attrSource] != opened || !strings.Contains(note, row.says) || !strings.Contains(note, open) || strings.Contains(note, claims) {
			t.Errorf("%s: %q", name, st.Spec)
		}
	}
}
