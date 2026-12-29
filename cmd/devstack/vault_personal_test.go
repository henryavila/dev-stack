package main

import (
	"os"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/config"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// O validate e a captura têm cada um a sua cópia da regra do nome de chave, porque um não
// importa o outro: aqui as duas respondem o mesmo.
func TestNomeDeChaveNosDois(t *testing.T) {
	c := newTarget(t, "env-file")
	c.ref.Items = []domain.Resource{c.item("fixture-a/x", "glob", "certs/*")}
	for name, want := range map[string]bool{
		"id_rsa": true, "ID_RSA": true, "id_trabalho": true, "id_meu-nome": true, "id_": true, "id_rsa.pem": true, "id_dsa.old": true, "id_ecdsa_sk.1": true,
		"id_ed25519.bak": true, "id_xmss.x": true, "id_rsa.pub.bak": true, "id_rsa2.json": true,
		"id_rsa.pub": false, "id_trabalho.PUB": false, "id_mapping.json": false, "id_token.key": false, "id_a.rsa": false, "idrsa": false, "x_id_rsa": false,
	} {
		_, problems := config.Load(config.Input{Dir: c.dir, Files: map[string][]byte{".devstack/devstack.toml": []byte(
			"schema = 1\n[project]\nid = \"a\"\n[vault]\nrepo = \"d/n\"\n[vault.items.x]\nkind = \"file\"\npath = \"certs/" + name + "\"\n")}})
		putFile(t, c.dir+"/certs/"+name, "1")
		draft, _, err := c.vault(testkit.NewPrompt()).Capture(t.Context(), c.ref)
		if err == nil {
			err = draft.Discard()
		}
		if (len(problems) != 0) != want || (err != nil) != want {
			t.Errorf("%s: recusa %v; validate = %+v, captura = %v", name, want, problems, err)
		}
		if err := os.RemoveAll(c.dir + "/certs"); err != nil {
			t.Fatal(err)
		}
	}
}

// O item file que o validate passou a recusar não abre mais no edit. A saída do ADR 0031:
// apagar o arquivo do escopo do cofre, à mão, e capturar de novo o resto.
func TestChaveNoCofreSaiRefazendoOEscopo(t *testing.T) {
	c := newTarget(t, "env-file")
	c.steps(t, c.work, "fetch -q origin", "checkout -q -B main origin/main")
	c.publishItem(t, "chave", "file", "id_rsa", valueSentinel)
	c.steps(t, c.work, "push -q origin HEAD:main")
	putFile(t, c.dir+"/.gitignore", ".env\ncerts/\nid_rsa\n")
	v := c.vault(testkit.NewPrompt("s"))
	if diff, err := c.capture(t, v, true); err != nil || diff != "A: nova" {
		t.Fatalf("%q, %v", diff, err)
	}
	has := func() bool {
		m := c.other()
		m.mustRefresh(t)
		err := m.apply(t, c.item("fixture-a/chave", "file", "id_rsa"))
		if err != nil && !strings.Contains(err.Error(), "não tem o item") {
			t.Fatal(err)
		}
		return err == nil
	}
	if !has() {
		t.Fatal("a chave não estava no cofre")
	}
	c.applies(t)
	c.steps(t, c.clone(t), "rm -q "+sealedFile, "commit -qm refaz", "push -q")
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt("s", "s")), true); err != nil || diff != "A: nova" {
		t.Errorf("de novo: %q, %v", diff, err)
	}
	if has() || c.published(t) != "A=1\n" {
		t.Errorf("a chave ficou, ou o .env não voltou: %q", c.published(t))
	}
}
