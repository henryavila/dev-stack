package vault

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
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

// O padrão do glob não diz o nome dos arquivos. O nome de chave é recusado aqui, com ou sem
// chave dentro; outro id_* só com uma, também a que noutro nome seria de aplicação.
func TestCapturaNomeDeChaveNoGlob(t *testing.T) {
	const byName, byKey = "basta dar outro nome", "tem a chave privada"
	putty := "PuTTY-User-Key" + "-File-3: x\n" + sentinel
	for _, f := range []struct{ name, text, says string }{
		{"ID_rsa", sentinel, byName}, {"id_trabalho", sentinel, byName}, {"id_rsa.pub.bak", sentinel, byName}, {"id_ed25519.old", sentinel, byName},
		{"id_rsa", apps()[1], byKey}, {"id_trabalho.old", apps()[1], byKey}, {"id_token.key", apps()[0], byKey}, {"id_casa.ppk", putty, byKey},
		{"id_rsa.pub", "pública", ""}, {"id_mapping.json", "{}", ""}, {"id_token.key", "1", ""}, {"app.key", apps()[1], ""}, {"id.pem", apps()[1], ""},
	} {
		c := newCell(t, kindGlob)
		c.r = ask4(kindGlob, "certs/*")
		c.ok(c.MkdirAll(project+"/certs", 0o700))
		c.put(project+"/certs/"+f.name, f.text)
		if f.says == "" {
			if _, diff := c.begin(c.person(), project); diff != "certs/"+f.name+": nova" {
				t.Errorf("%s: %q", f.name, diff)
			}
			continue
		}
		n := c.n
		_, _, err := c.person().Capture(t.Context(), ref(project, c.r))
		refused(t, err, "item: certs/"+f.name+" ")
		refused(t, err, f.says)
		if c.n != n || f.says == byName && strings.Contains(err.Error(), "troque") {
			t.Errorf("%s: gravou %q, ou manda trocar o que não é chave: %v", f.name, c.names[n:], err)
		}
	}
}

// A chave que um glob já pôs no cofre sai pelo edit, esvaziada ou apagada; enquanto está
// lá, o edit do resto funciona, e quem volta ao editor pode pô-la de novo.
func TestEditTiraChaveDoGlob(t *testing.T) {
	const old = "certs/id_rsa"
	for name, edit := range map[string]func(c cell, dir string) error{
		"apagada":   func(c cell, dir string) error { return c.FS.Remove(dir + "/id_rsa") },
		"esvaziada": func(c cell, dir string) error { return c.FS.WriteFile(dir+"/id_rsa", nil, 0o600) },
		"fica":      func(c cell, dir string) error { return c.FS.WriteFile(dir+"/z.pem", []byte("2"), 0o600) },
	} {
		c := newCell(t, kindGlob)
		c.r = ask4(kindGlob, "certs/*")
		c.vault("item", kindGlob, old, own()["SSH"], "certs/z.pem", "0")
		c.edit = func(call host.Call) error { return edit(c, call.Argv[1][:strings.LastIndex(call.Argv[1], "/")]) }
		d, _ := c.begin(c.person("s"), "")
		diff, err := d.Edit(t.Context())
		c.ok(err)
		c.ok(d.Seal(t.Context()))
		if want := map[bool]string{true: "certs/z.pem: mudou", false: old + ": saiu"}[name == "fica"]; seen(diff) != want {
			t.Errorf("%s: %q, quer %q", name, seen(diff), want)
		}
		items, err := seal.Decrypt([]byte(c.text(c.clone()+"/fixture-a.age")), "fixture-a", c.id)
		c.ok(err)
		if got := len(items[0].Files); got != map[bool]int{true: 2, false: 1}[name == "fica"] {
			t.Errorf("%s: %d arquivos no cofre", name, got)
		}
	}

	c := newCell(t, kindGlob)
	c.r = ask4(kindGlob, "certs/*")
	c.vault("item", kindGlob, "certs/a", "0", "certs/z", "0")
	round := 0
	c.edit = func(call host.Call) error {
		if round++; round == 1 {
			c.ok(c.FS.Remove(call.Argv[1]))
			return c.FS.WriteFile(call.Argv[2], []byte(own()["SSH"]), 0o600)
		}
		return errors.Join(c.FS.WriteFile(call.Argv[1], []byte("1"), 0o600), c.FS.WriteFile(call.Argv[2], []byte("0"), 0o600))
	}
	d, _ := c.begin(c.person("s", "s"), "")
	if diff, err := d.Edit(t.Context()); err != nil || seen(diff) != "certs/a: mudou" {
		t.Errorf("na segunda volta: %q, %v", seen(diff), err)
	}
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

// Um id_* com chave em formato de aplicação é a chave de uma pessoa em todo tipo, e não só
// no glob; a pública e o outro nome passam.
func TestCapturaChaveDeAplicacaoComNomeDePessoa(t *testing.T) {
	putty := "PuTTY-User-Key" + "-File-3: x\n" + sentinel
	for _, f := range []struct{ kind, path, text, key string }{
		{kindFile, "id_trabalho.pem", apps()[1], "id_trabalho.pem"}, {kindFile, "certs/ID_casa.ppk", putty, "certs/ID_casa.ppk"},
		{kindGlob, "certs/id_trabalho.pem", apps()[1], "certs/id_trabalho.pem"},
		{kindEnv, "id_app.env", apps()[0], "K"}, {kindJSON, "~/id_app.json", apps()[0], "k"},
		{kindFile, "id_trabalho.pem.pub", apps()[1], ""}, {kindFile, "trabalho.pem", apps()[1], ""},
	} {
		c := newCell(t, f.kind)
		dest, name := project+"/"+f.path, f.path
		switch f.kind {
		case kindJSON:
			dest = home + strings.TrimPrefix(f.path, "~")
		case kindGlob:
			name = "certs/*.pem"
		}
		c.r.Spec["path"] = name
		c.ok(c.MkdirAll(project+"/certs", 0o700))
		escaped := strings.ReplaceAll(f.text, "\n", `\n`)
		c.put(dest, map[string]string{kindEnv: "K=\"" + escaped + "\"\n", kindJSON: `{"k": "` + escaped + `"}`}[f.kind]+
			map[bool]string{true: f.text}[f.kind == kindFile || f.kind == kindGlob])
		if f.key == "" {
			if _, diff := c.begin(c.person(), project); diff != f.path+": nova" {
				t.Errorf("%s: %q", f.path, diff)
			}
			continue
		}
		c.refuses("item: "+f.key+" tem", "(SSH)")
	}
}

// Só no glob o arquivo apagado do rascunho é retirada; nos outros tipos é erro, e nada sai
// do cofre.
func TestEditRascunhoApagado(t *testing.T) {
	for _, kind := range []string{kindEnv, kindFile, kindJSON} {
		c := newCell(t, kind)
		c.there("v1")
		c.edit = func(call host.Call) error { return c.FS.Remove(call.Argv[1]) }
		d, _ := c.begin(c.person("n"), "")
		if diff, err := d.Edit(t.Context()); !errors.Is(err, fs.ErrNotExist) || c.stored() != "v1" {
			t.Errorf("%s: %q, %v", kind, seen(diff), err)
		}
	}
}
