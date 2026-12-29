package vault

import (
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// armor é um arquivo com o cabeçalho de uma chave e conteúdo falso. Vai montado aos
// pedaços: o repositório é público, e nada nele parece uma chave de verdade.
func armor(kind string) string {
	return "-----BEGIN " + kind + "-----\n" + sentinel + "\n-----END " + kind + "-----\n"
}

// own são os cabeçalhos das chaves de uma pessoa; apps, os das chaves de aplicação.
func own() map[string]string {
	return map[string]string{
		"SSH": armor("OPENSSH " + "PRIVATE KEY"), "gpg": armor("PGP " + "PRIVATE KEY BLOCK"),
		"age": "# nota\nAGE-SECRET" + "-KEY-PQ-1" + sentinel + "\n",
	}
}

func apps() []string {
	return []string{armor("PRIVATE KEY"), armor("RSA " + "PRIVATE KEY"), armor("EC " + "PRIVATE KEY"), armor("PGP PUBLIC KEY BLOCK")}
}

// holds põe text como o valor de K no destino, na forma do tipo.
func (c cell) holds(text string) {
	escaped := strings.ReplaceAll(text, "\n", `\n`)
	switch c.kind {
	case kindEnv:
		c.put(c.dest(), "Z=0\nK=\""+escaped+"\"\n")
	case kindJSON:
		c.put(c.dest(), `{"k": {"a": "`+escaped+`"}}`)
	default:
		c.put(c.dest(), text)
	}
}

// refuses captura e confere que a recusa diz o item e a chave, e que nada foi gravado.
func (c cell) refuses(wants ...string) {
	c.t.Helper()
	n := c.n
	_, _, err := c.person("s", "s").Capture(c.t.Context(), ref(project, c.r))
	for _, want := range append(wants, "item: ", "nunca entra no cofre") {
		refused(c.t, err, want)
	}
	if c.n != n {
		c.t.Errorf("%s: gravou %q", c.kind, c.names[n:])
	}
}

// A chave de uma pessoa é recusada pelo conteúdo nos quatro tipos, antes de qualquer
// gravação, também com a quebra de linha escapada; a de aplicação entra.
func TestCapturaChavePessoal(t *testing.T) {
	for _, kind := range []string{kindEnv, kindFile, kindGlob, kindJSON} {
		key := map[string]string{kindEnv: "K", kindFile: "k.pem", kindGlob: "certs/k.pem", kindJSON: "k"}[kind]
		c := newCell(t, kind)
		c.there("v1")
		c.ok(c.apply(c.r))
		for what, text := range own() {
			c.holds(text)
			c.refuses("item: "+key+" tem", "("+what+")")
		}
		for _, text := range apps() {
			c.holds(text)
			if _, diff := c.begin(c.person(), project); diff != key+": mudou" {
				t.Errorf("%s, chave de aplicação: %q", kind, diff)
			}
		}
	}
}

// No .env, também entre aspas com a quebra de verdade e num comentário, que não tem chave.
func TestCapturaChavePessoalNoEnv(t *testing.T) {
	c := newCell(t, kindEnv)
	c.there("v1")
	c.ok(c.apply(c.r))
	c.put(c.dest(), "Z=0\nK=\""+own()["SSH"]+"\"\n")
	c.refuses("item: K tem")
	c.put(c.dest(), "Z=0\nK=v1\n# "+strings.ReplaceAll(own()["SSH"], "\n", " ")+"\n")
	c.refuses("item: .env tem")
}

// A que o cofre já tem, de antes da regra, também para a captura.
func TestCapturaChavePessoalDoCofre(t *testing.T) {
	c := newCell(t, kindGlob)
	c.vault("item", kindGlob, "certs/k.pem", "1", "certs/z.pem", own()["SSH"])
	c.ok(c.apply(c.r))
	c.put(c.dest(), "2")
	c.refuses("item: certs/z.pem tem", "vault edit")
}

// O padrão do glob não diz o nome dos arquivos: o id_* sem .pub é recusado quando aparece.
func TestCapturaNomeDeChaveNoGlob(t *testing.T) {
	c := newCell(t, kindGlob)
	c.r = ask4(kindGlob, "certs/*")
	c.ok(c.MkdirAll(project+"/certs", 0o700))
	c.put(project+"/certs/id_rsa.pub", "pública")
	if _, diff := c.begin(c.person(), project); diff != "certs/id_rsa.pub: nova" {
		t.Errorf("%q", diff)
	}
	c.put(project+"/certs/ID_rsa", apps()[1])
	c.refuses("item: certs/ID_rsa tem", "pelo nome")
}

// O edit recusa o que a pessoa colou, oferece o editor de novo e não toca no clone; e é
// por ele que a chave que já estava no cofre sai.
func TestEditChavePessoal(t *testing.T) {
	c := newCell(t, kindEnv)
	bad := "Z=0\nK=\"" + strings.ReplaceAll(own()["SSH"], "\n", `\n`) + "\"\n"
	c.there("v1")
	before := c.text(c.clone() + "/fixture-a.age")
	c.edit = func(call host.Call) error { return c.FS.WriteFile(call.Argv[1], []byte(bad), 0o600) }
	d, _ := c.begin(c.person("n"), "")
	_, err := d.Edit(t.Context())
	refused(t, err, "item: K tem")
	c.ok(d.Discard())
	if left, err := c.ReadDir(data + "/tmp"); len(left) != 0 || c.text(c.clone()+"/fixture-a.age") != before {
		t.Errorf("sobrou %v, %v, ou o clone mudou", left, err)
	}

	c.vault("item", kindEnv, ".env", bad)
	c.edit = func(call host.Call) error { return c.FS.WriteFile(call.Argv[1], []byte("Z=0\n"), 0o600) }
	d, _ = c.begin(c.person("s"), "")
	diff, err := d.Edit(t.Context())
	c.ok(err)
	c.ok(d.Seal(t.Context()))
	if !slices.Equal(diff, []provider.VaultDiff{{Item: "item", Key: "K", Change: "saiu"}}) || c.env() != "Z=0\n" {
		t.Errorf("%q, cofre = %q", seen(diff), c.env())
	}
}
