package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newKeeper é a mesa com um segundo item, o glob certs/*.pem, já no cofre com a.pem e
// b.pem.
func newKeeper(t *testing.T) desk {
	t.Helper()
	d := newDesk(t, "A=1\n")
	d.accept(t)
	d.link(t, "mkdir", "ln")
	d.project(t, "p", "schema = 1\n[project]\nid = \"fixture-a\"\n[vault]\nrepo = \""+d.repo+
		"\"\n[vault.items.env]\nkind = \"env-file\"\npath = \".env\"\n[vault.items.pems]\nkind = \"glob\"\npath = \"certs/*.pem\"\n")
	putFile(t, d.dir+"/certs/a.pem", "um")
	putFile(t, d.dir+"/certs/b.pem", "dois")
	if code, out, errb := d.run(t, d.dir, "vault", "capture", "--commit", "--push"); code != 0 {
		t.Fatalf("captura: %d %s%s", code, out, errb)
	}
	return d
}

// pems são os arquivos do glob que o cofre publicado dá a uma máquina limpa.
func (d desk) pems(t *testing.T) string {
	t.Helper()
	other, dir := d.other(), filepath.Join(d.root, "limpa")
	for _, name := range []string{other.data, dir} {
		if err := os.RemoveAll(name); err != nil {
			t.Fatal(err)
		}
	}
	d.ignoredProject(t, "limpa", "certs/\n")
	other.mustRefresh(t)
	r := d.item("fixture-a/pems", "glob", "certs/*.pem")
	r.Spec["dir"] = dir
	if err := other.apply(t, r); err != nil {
		t.Fatal(err)
	}
	var out []string
	found, _ := filepath.Glob(dir + "/certs/*")
	for _, name := range found {
		out = append(out, filepath.Base(name)+"="+fileText(t, name))
	}
	return strings.Join(out, " ")
}

// inDraft é o editor: dir é a pasta do glob no rascunho, e root, a do rascunho.
const inDraft = "for last; do :; done\ndir=\"${last%/*}\"; root=\"${dir%/*}\"\n"

// O que o editor cria no rascunho e não entra no cofre é erro com o nome, também com
// --json, no edit e na captura; nada é gravado, e o rascunho sai.
func TestBinarioRascunhoRecusaNovo(t *testing.T) {
	d := newKeeper(t)
	put := "echo " + valueSentinel + " > "
	head := d.output(t, d.origin, "rev-parse", "main")
	for name, c := range map[string]struct{ script, says string }{
		"não casa":       {put + "\"$dir/nota.txt\"", "/2-pems/nota.txt"},
		"oculto":         {put + "\"$dir/.c.pem\"", "/2-pems/.c.pem"},
		"subpasta":       {"mkdir \"$dir/d\"; " + put + "\"$dir/d/c.pem\"", "/2-pems/d/c.pem"},
		"link":           {"ln -s \"$last\" \"$dir/c.pem\"", `/2-pems/c.pem" não é um arquivo comum`},
		"raiz":           {put + "\"$root/c.pem\"", "/c.pem"},
		"pasta da raiz":  {"mkdir \"$root/d\"; " + put + "\"$root/d/c.pem\"", "/d/c.pem"},
		"nome de chave":  {put + "\"$dir/id_rsa.pem\"", "certs/id_rsa.pem foi recusado"},
		"chave pessoal":  {"echo '-----BEGIN OPENSSH " + "PRIVATE KEY-----" + valueSentinel + "' > \"$dir/c.pem\"", "certs/c.pem tem a chave privada"},
		"outra caixa":    {put + "\"$dir/A.pem\"", "duas caixas"},
		"nome invisível": {put + "\"$dir/c$(printf '\\033')[2J.pem\"", `c\x1b[2J.pem`},
		"4913 com texto": {put + "\"$dir/4913\"", "/2-pems/4913"},
		"com temporário": {put + "\"$dir/nota.txt~\"; " + put + "\"$dir/nota.txt\"", "/2-pems/nota.txt\""},
	} {
		for _, args := range [][]string{{"vault", "edit"}, {"vault", "capture", "--json"}} {
			d.program(t, "ed", inDraft+c.script+"\n")
			tty := d.start(t, append(args, "--commit", "--push")...)
			tty.answer(t, "abrir o editor de novo?", "n")
			code := tty.end(t)
			said := tty.out.String()
			d.clean(t, said, tty.all)
			if strings.ContainsRune(tty.all+said, '\x1b') {
				t.Errorf("%s: controle cru no terminal", name)
			}
			if args[1] == "capture" {
				it := itemsOf(t, said)["vault capture"]
				if said = it.Detail; it.State != "fail" {
					t.Errorf("%s: %+v", name, it)
				}
			}
			if code != 1 || !strings.Contains(said, c.says) || !strings.Contains(said, "rascunho é apagado") {
				t.Errorf("%s, %q: %d %s", name, args, code, said)
			}
		}
	}
	if d.output(t, d.origin, "rev-parse", "main") != head || d.output(t, d.clone(t), "status", "--porcelain") != "" {
		t.Error("gravou no cofre")
	}
}

// O arquivo novo que casa entra, também com um apagado e depois de voltar ao editor; os
// temporários do editor não travam quem só salvou, nem entram.
func TestBinarioRascunhoNovo(t *testing.T) {
	d := newKeeper(t)
	const temps = "echo x > \"$dir/a.pem~\"; echo x > \"$dir/.a.pem.swp\"; echo x > \"$dir/#a.pem#\"; : > \"$dir/4913\"; ln -s nada \"$dir/.#a.pem\"; echo x > \"$root/1-env~\"\n"
	for _, c := range []struct{ name, script, again, says, want string }{
		{"só salvou", temps, "", "o cofre já tem tudo", "a.pem=um b.pem=dois"},
		{"novo", temps + "printf três > \"$dir/c.pem\"\n", "", "certs/c.pem: nova", "a.pem=um b.pem=dois c.pem=três"},
		{"novo e apagado", "rm \"$dir/b.pem\"; printf quatro > \"$dir/d.pem\"\n", "", "certs/b.pem: saiu, certs/d.pem: nova", "a.pem=um c.pem=três d.pem=quatro"},
		{"de volta ao editor", "if [ -e \"$dir/e\" ]; then mv \"$dir/e\" \"$dir/e.pem\"; else printf cinco > \"$dir/e\"; fi\n", "s", "certs/e.pem: nova",
			"a.pem=um c.pem=três d.pem=quatro e.pem=cinco"},
	} {
		d.program(t, "ed", inDraft+c.script)
		tty := d.start(t, "vault", "edit", "--commit", "--push")
		if c.again != "" {
			tty.answer(t, "abrir o editor de novo?", c.again)
		}
		code := tty.end(t)
		d.clean(t, tty.out.String(), tty.all)
		if code != 0 || !strings.Contains(tty.out.String(), c.says) {
			t.Errorf("%s: %d %s", c.name, code, tty.out)
		}
		if got := d.pems(t); got != c.want {
			t.Errorf("%s: cofre = %q, quer %q", c.name, got, c.want)
		}
	}
}

// Na captura, o novo do rascunho entra junto com o que mudou no destino.
func TestBinarioRascunhoNovoNaCaptura(t *testing.T) {
	d := newKeeper(t)
	putFile(t, d.dir+"/certs/a.pem", "outro")
	d.program(t, "ed", inDraft+"printf três > \"$dir/c.pem\"\n")
	tty := d.start(t, "vault", "capture", "--commit", "--push", "--json")
	if code, it := tty.end(t), itemsOf(t, tty.out.String())["fixture-a/pems"]; code != 0 || it.Detail != "certs/a.pem: mudou, certs/c.pem: nova" {
		t.Errorf("%d %+v", code, it)
	}
	if got := d.pems(t); got != "a.pem=outro b.pem=dois c.pem=três" {
		t.Errorf("cofre = %q", got)
	}
}
